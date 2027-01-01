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

# Reads the Bazel server PID from server.pid.txt, or returns empty text.
function Read-ServerPid {
  $raw = Get-Content -LiteralPath $pidFile -TotalCount 1 -ErrorAction SilentlyContinue
  if (-not $raw) { return '' }
  return "$raw".Trim()
}

# Maps each parent PID to its direct child PIDs.
function Get-ChildMap {
  $children = @{}
  if ($IsWindows) {
    $procs = Get-CimInstance -ClassName Win32_Process -Property ProcessId, ParentProcessId -ErrorAction SilentlyContinue
    if ($procs) {
      foreach ($p in $procs) {
        $ppid = [int]$p.ParentProcessId
        if (-not $children.ContainsKey($ppid)) {
          $children[$ppid] = [System.Collections.Generic.List[int]]::new()
        }
        $children[$ppid].Add([int]$p.ProcessId)
      }
    }
    return $children
  }
  $lines = & ps -eo pid=,ppid= 2>$null
  if ($lines) {
    foreach ($line in $lines) {
      $parts = $line.Trim() -split '\s+'
      if ($parts.Count -eq 2 -and $parts[0] -match '^\d+$' -and $parts[1] -match '^\d+$') {
        $ppid = [int]$parts[1]
        if (-not $children.ContainsKey($ppid)) {
          $children[$ppid] = [System.Collections.Generic.List[int]]::new()
        }
        $children[$ppid].Add([int]$parts[0])
      }
    }
  }
  return $children
}

# Returns the PIDs in the process trees rooted at RootIds.
function Get-ProcessTreeIds([AllowEmptyCollection()][int[]]$RootIds) {
  $seen = [System.Collections.Generic.HashSet[int]]::new()
  $queue = [System.Collections.Generic.Queue[int]]::new()
  foreach ($rootId in $RootIds) {
    if ($rootId -gt 0 -and $rootId -ne $PID -and $seen.Add($rootId)) {
      $queue.Enqueue($rootId)
    }
  }
  if ($queue.Count -eq 0) { return [int[]]@() }

  $children = Get-ChildMap
  while ($queue.Count -gt 0) {
    $current = $queue.Dequeue()
    if ($children.ContainsKey($current)) {
      foreach ($child in $children[$current]) {
        if ($child -gt 0 -and $child -ne $PID -and $seen.Add($child)) {
          $queue.Enqueue($child)
        }
      }
    }
  }

  $result = [System.Collections.Generic.List[int]]::new()
  foreach ($id in $seen) { $result.Add($id) }
  return $result.ToArray()
}

# Waits up to LimitSeconds for every process in Processes to exit. Returns the
# IDs of any processes still running when the limit expires.
function Wait-ProcessExit(
  [AllowEmptyCollection()][System.Diagnostics.Process[]]$Processes,
  [int]$LimitSeconds
) {
  $deadline = (Get-Date).AddSeconds($LimitSeconds)
  $pending = [System.Collections.Generic.List[System.Diagnostics.Process]]::new()
  foreach ($proc in $Processes) {
    if ($proc) { $pending.Add($proc) }
  }
  while ($pending.Count -gt 0) {
    $still = [System.Collections.Generic.List[System.Diagnostics.Process]]::new()
    foreach ($proc in $pending) {
      $exited = $true
      try { $exited = $proc.HasExited } catch { $exited = $true }
      if (-not $exited) { $still.Add($proc) }
    }
    $pending = $still
    if ($pending.Count -eq 0) { break }
    $leftMs = [int](($deadline - (Get-Date)).TotalMilliseconds)
    if ($leftMs -le 0) { break }
    $slice = [Math]::Min(200, $leftMs)
    try {
      [void]$pending[0].WaitForExit($slice)
    } catch {
      Start-Sleep -Milliseconds $slice
    }
  }

  $ids = [System.Collections.Generic.List[int]]::new()
  foreach ($proc in $pending) { $ids.Add($proc.Id) }
  return $ids.ToArray()
}

# Writes the server's threads to a file. Bound attachment so a stuck JVM cannot
# consume the retry budget.
function Save-Threads([string]$File) {
  $serverPid = Read-ServerPid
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
$killWaitSeconds = if ($env:HANG_KILL_WAIT_SECONDS) { [int]$env:HANG_KILL_WAIT_SECONDS } else { 30 }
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
    $serverPid = Read-ServerPid
    $rootIds = [System.Collections.Generic.List[int]]::new()
    $rootIds.Add($client.Id)
    if ($serverPid -match '^[1-9][0-9]+$') { $rootIds.Add([int]$serverPid) }

    $tracked = @{}
    $tracked[$client.Id] = $client
    $seen = [System.Collections.Generic.HashSet[int]]::new()
    [void]$seen.Add($client.Id)

    try {
      # Snapshot both process trees before killing so their handles stay pinned
      # until every killed process has exited and released its files.
      foreach ($id in (Get-ProcessTreeIds $rootIds.ToArray())) {
        if ($seen.Add($id)) {
          $proc = Get-Process -Id $id -ErrorAction SilentlyContinue
          if ($proc) {
            try { $null = $proc.Handle } catch {}
            $tracked[$id] = $proc
          }
        }
      }

      if ($serverPid -match '^[1-9][0-9]+$') {
        $server = $tracked[[int]$serverPid]
        if ($IsWindows) {
          cmd /c "taskkill /T /F /PID $serverPid >nul 2>&1"
        } elseif ($server) {
          try { if (-not $server.HasExited) { $server.Kill($true) } } catch {}
        }
      }
      # The bazel client waits behind the stuck command, so kill both process
      # trees: the server's holds the stuck action.
      if ($IsWindows) {
        cmd /c "taskkill /T /F /PID $($client.Id) >nul 2>&1"
      } else {
        try { if (-not $client.HasExited) { $client.Kill($true) } } catch {}
      }

      # Catch any child spawned between the snapshot and the kill.
      $knownIds = [System.Collections.Generic.List[int]]::new()
      foreach ($id in $seen) { $knownIds.Add($id) }
      foreach ($id in (Get-ProcessTreeIds $knownIds.ToArray())) {
        if ($seen.Add($id)) {
          $proc = Get-Process -Id $id -ErrorAction SilentlyContinue
          if ($proc) {
            try { $null = $proc.Handle } catch {}
            $tracked[$id] = $proc
          }
          if ($IsWindows) {
            cmd /c "taskkill /T /F /PID $id >nul 2>&1"
          } elseif ($proc) {
            try { if (-not $proc.HasExited) { $proc.Kill($true) } } catch {}
          }
        }
      }

      $waitList = [System.Collections.Generic.List[System.Diagnostics.Process]]::new()
      foreach ($proc in $tracked.Values) { $waitList.Add($proc) }
      $remaining = @(Wait-ProcessExit $waitList.ToArray() $killWaitSeconds)
      if ($remaining.Count -gt 0) {
        Write-Output "::warning::killed bazel processes still running after $killWaitSeconds seconds: $($remaining -join ', ')"
      }
    } finally {
      foreach ($proc in $tracked.Values) {
        if ($proc) { $proc.Dispose() }
      }
    }
  }
}
Write-Output "::error::bazel timed out after $attempts attempt(s)"
exit 1
