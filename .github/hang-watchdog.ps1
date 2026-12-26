# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs one Bazel command with a time limit, for the macOS and Windows binary jobs.
# Bazel's own workspace status action sometimes never finishes on
# windows-latest, even after the test passed (main run 50440387715).
# Past the limit this saves server thread dumps under OutDir, kills Bazel,
# and retries once. A hang on the last attempt fails.
# A command that ends by itself returns its own exit code with no retry.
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

$attempts = 2
for ($attempt = 1; $attempt -le $attempts; $attempt++) {
  $client = Start-Process -FilePath $bazel -ArgumentList $BazelArgs -NoNewWindow -PassThru
  # Windows PowerShell keeps ExitCode only if the handle is opened at once.
  $null = $client.Handle
  if ($client.WaitForExit($Minutes * 60000)) { exit $client.ExitCode }

  $dir = Join-Path $OutDir "attempt$attempt"
  New-Item -ItemType Directory -Force $dir | Out-Null
  Write-Output "::warning::bazel ran past $Minutes minutes (attempt $attempt); saving a thread dump"
  $pidFile = Join-Path $outputBase 'server/server.pid.txt'
  # A failed copy or kill must not stop the retry.
  & {
    $ErrorActionPreference = 'Continue'
    # java.log contains client environment values. Save only Bazel's periodic
    # thread dumps before attaching, since jcmd itself can hang.
    Copy-Item "$outputBase/server/thread_dumps/thread_dump.*.txt" $dir -ErrorAction SilentlyContinue
    $serverPid = Get-Content -LiteralPath $pidFile -ErrorAction SilentlyContinue
    if ($serverPid -match '^[1-9][0-9]+$') {
      $server = Get-Process -Id $serverPid -ErrorAction SilentlyContinue
      if ($server -and $jcmd) {
        # Bound attachment so a stuck JVM cannot consume the retry budget.
        $stderr = New-TemporaryFile
        try {
          $dump = Start-Process $jcmd -ArgumentList $serverPid, 'Thread.print', '-l' -PassThru `
            -RedirectStandardOutput "$dir/jcmd-threads.txt" -RedirectStandardError $stderr.FullName
          if ($dump -and -not $dump.WaitForExit(15000)) { $dump.Kill() }
        } finally {
          Remove-Item $stderr.FullName -ErrorAction SilentlyContinue
        }
      }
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
