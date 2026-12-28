# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs one Bazel command with a time limit, for the macOS and Windows binary jobs.
# Bazel's own workspace status action sometimes never finishes on
# windows-latest, even after the test passed (main run 50440387715).
# On macos-latest the client sometimes waits on after its server has finished
# (tbhb-dev/afakt#1835), so three idle checks in a row count as a hang too.
# This then saves server thread dumps under OutDir, kills Bazel, and retries
# once. A hang on the last attempt fails.
# A command that ends by itself returns its own exit code with no retry. With 37,
# the client lost its server, so this saves the threads of a server that still
# runs (tbhb-dev/afakt#1805).
#
#   hang-watchdog.ps1 -Minutes 12 -OutDir DIR -- test --config=ci //pkg:target
param(
  [Parameter(Mandatory = $true)][int]$Minutes,
  [Parameter(Mandatory = $true)][string]$OutDir,
  [Parameter(Mandatory = $true, ValueFromRemainingArguments = $true)][string[]]$BazelArgs
)
$ErrorActionPreference = 'Stop'
$bazel = (Get-Command bazel -CommandType Application | Select-Object -First 1).Source
# Bazel's embedded JDK has no jcmd, so use the runner's.
$jcmd = if ($IsWindows) { "$env:JAVA_HOME/bin/jcmd.exe" } else { "$env:JAVA_HOME/bin/jcmd" }
if (-not (Test-Path $jcmd)) { $jcmd = (Get-Command jcmd -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source }
# Read this now: once a command hangs, bazel info waits behind it.
$outputBase = (& $bazel info output_base).Trim()

$pidFile = Join-Path $outputBase 'server/server.pid.txt'

# Writes the server's threads to a file. Bound attachment so a stuck JVM cannot
# consume the retry budget.
function Save-Threads([string]$File) {
  $serverPid = Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue
  if (-not $jcmd -or $serverPid -notmatch '^[1-9][0-9]+$') { return }
  $stderr = New-TemporaryFile
  try {
    $dump = Start-Process $jcmd -ArgumentList $serverPid, 'Thread.print', '-l' -PassThru `
      -RedirectStandardOutput $File -RedirectStandardError $stderr.FullName
    if ($dump -and -not $dump.WaitForExit(15000)) { $dump.Kill() }
  } finally {
    Remove-Item $stderr.FullName -ErrorAction SilentlyContinue
  }
}

# Saves the server's threads, and what keep-crash.sh recorded about the client's
# connection. A failure here must not change the result of the command.
function Save-Connection([string]$Dir) {
  try {
    New-Item -ItemType Directory -Force $Dir | Out-Null
    Copy-Item "$env:RUNNER_TEMP/server-memory.log" $Dir -ErrorAction SilentlyContinue
    Save-Threads "$Dir/jcmd-threads.txt"
  } catch {
    Write-Output "::warning::couldn't save the state of the connection: $_"
  }
}

# Bazel's server has this thread only between two commands. A long, quiet test
# doesn't look idle.
function Test-ServerIdle {
  $file = New-TemporaryFile
  try {
    Save-Threads $file.FullName
    return [bool](Select-String -LiteralPath $file.FullName -Pattern '"idle-server-tasks' -Quiet)
  } catch {
    return $false
  } finally {
    Remove-Item $file.FullName -ErrorAction SilentlyContinue
  }
}

# Not a parameter, because PowerShell would give it the first Bazel argument.
$checkSeconds = if ($env:HANG_CHECK_SECONDS) { [int]$env:HANG_CHECK_SECONDS } else { 30 }
$attempts = 2
for ($attempt = 1; $attempt -le $attempts; $attempt++) {
  $client = Start-Process -FilePath $bazel -ArgumentList $BazelArgs -NoNewWindow -PassThru
  # Windows PowerShell keeps ExitCode only if the handle is opened at once.
  $null = $client.Handle
  $limit = (Get-Date).AddMinutes($Minutes)
  $idle = 0
  while (-not $client.WaitForExit($checkSeconds * 1000) -and $idle -lt 3 -and (Get-Date) -lt $limit) {
    if (Test-ServerIdle) { $idle++ } else { $idle = 0 }
  }
  if ($client.HasExited) {
    if ($client.ExitCode -eq 37) { Save-Connection "$OutDir/lost-connection" }
    exit $client.ExitCode
  }

  $dir = Join-Path $OutDir "attempt$attempt"
  New-Item -ItemType Directory -Force $dir | Out-Null
  $reason = if ($idle -ge 3) { "didn't end after its server finished" } else { "ran past $Minutes minutes" }
  Write-Output "::warning::bazel $reason (attempt $attempt); saving a thread dump"
  # A failed copy or kill must not stop the retry.
  & {
    $ErrorActionPreference = 'Continue'
    # java.log contains client environment values. Save only Bazel's periodic
    # thread dumps before attaching, since jcmd itself can hang.
    Copy-Item "$outputBase/server/thread_dumps/thread_dump.*.txt" $dir -ErrorAction SilentlyContinue
    # The stacks of the client show what it waits for.
    if ($IsMacOS) {
      $sample = Start-Process sample -ArgumentList $client.Id, 2, '-file', "$dir/client-stacks.txt" -NoNewWindow -PassThru
      if (-not $sample.WaitForExit(15000)) { $sample.Kill() }
    }
    Save-Connection $dir
    $serverPid = Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue
    if ($serverPid -match '^[1-9][0-9]+$') {
      $server = Get-Process -Id $serverPid -ErrorAction SilentlyContinue
      if ($IsWindows) {
        cmd /c "taskkill /T /F /PID $serverPid >nul 2>&1"
      } elseif ($server -and -not $server.HasExited) {
        $server.Kill($true)
      }
    }
    # The bazel client waits behind the stuck command, so kill both process
    # trees: the server's holds the stuck action.
    if ($IsWindows) {
      cmd /c "taskkill /T /F /PID $($client.Id) >nul 2>&1"
    } elseif (-not $client.HasExited) {
      $client.Kill($true)
    }
  }
  $client.WaitForExit()
}
Write-Output "::error::bazel timed out after $attempts attempt(s)"
exit 1
