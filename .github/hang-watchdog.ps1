# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs one Bazel command with a time limit, for the macOS and Windows binary jobs.
# Bazel's own workspace status action sometimes never finishes on
# windows-latest, even after the test passed (main run 50440387715).
# Past the limit this saves server thread dumps under OutDir, kills Bazel,
# and retries once. A hang on the last attempt fails.
# If Bazel exits non-zero and its server is gone, this saves crash diagnostics
# under OutDir/crash (no java.log, heap dumps, core files, args, or env) and
# returns that exit code with no retry.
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
$started = [DateTime]::UtcNow
$sampleFile = $null
$sampler = $null
if ($IsMacOS) {
  try {
    $sampleFile = (New-TemporaryFile).FullName
    $psi = [System.Diagnostics.ProcessStartInfo]::new('/bin/sh')
    $psi.UseShellExecute = $false
    foreach ($arg in @(
      '-c',
      'while :; do { date -u +%FT%TZ; vm_stat; sysctl vm.swapusage; p=$(cat "$1" 2>/dev/null); case "$p" in ""|*[!0-9]*|0*) echo server_rss_kib=no-pid ;; *) printf server_rss_kib=; ps -o rss= -p "$p" 2>/dev/null || echo gone ;; esac; echo ---; } >> "$2" 2>/dev/null; sleep 10; done',
      '_', $pidFile, $sampleFile
    )) { $psi.ArgumentList.Add($arg) }
    $sampler = [System.Diagnostics.Process]::Start($psi)
  } catch { $sampler = $null }
}

$attempts = 2
try {
  for ($attempt = 1; $attempt -le $attempts; $attempt++) {
    $client = Start-Process -FilePath $bazel -ArgumentList $BazelArgs -NoNewWindow -PassThru
    # Windows PowerShell keeps ExitCode only if the handle is opened at once.
    $null = $client.Handle
    if ($client.WaitForExit($Minutes * 60000)) {
      $code = $client.ExitCode
      if ($code -ne 0) {
        try {
          $serverPid = Get-Content -LiteralPath $pidFile -TotalCount 1 -ErrorAction SilentlyContinue
          if ($serverPid) { $serverPid = $serverPid.Trim() }
          if ($serverPid -notmatch '^[1-9][0-9]+$' -or -not (Get-Process -Id $serverPid -ErrorAction SilentlyContinue)) {
            if ($sampler -and -not $sampler.HasExited) { $sampler.Kill($true); $null = $sampler.WaitForExit(2000) }
            $dir = Join-Path $OutDir 'crash'
            Write-Output "::warning::bazel exited with code $code and its server is gone; saving crash diagnostics to $dir"
            $ps = [powershell]::Create().AddScript({
              param($outBase, $dir, $started, $sampleFile, $isMac)
              $ErrorActionPreference = 'Continue'
              New-Item -ItemType Directory -Force $dir | Out-Null
              $jvmOut = Join-Path $outBase 'server/jvm.out'
              if (Test-Path -LiteralPath $jvmOut) {
                $skip = $false
                $kept = @(foreach ($line in [System.IO.File]::ReadLines($jvmOut)) {
                  if ($line -eq 'Environment Variables:') { $skip = $true }
                  elseif ($skip -and $line -eq '') { $skip = $false }
                  elseif (-not $skip) { $line }
                })
                [System.IO.File]::WriteAllLines((Join-Path $dir 'jvm.out'), [string[]]$kept)
              }
              if (-not $isMac) { return }
              if ($sampleFile -and (Test-Path -LiteralPath $sampleFile)) {
                Copy-Item -LiteralPath $sampleFile -Destination (Join-Path $dir 'memory.log') -ErrorAction SilentlyContinue
              }
              foreach ($r in '/Library/Logs/DiagnosticReports', (Join-Path $HOME 'Library/Logs/DiagnosticReports')) {
                if (Test-Path -LiteralPath $r) {
                  $sys = $r -eq '/Library/Logs/DiagnosticReports'
                  Get-ChildItem -LiteralPath $r -File -ErrorAction SilentlyContinue |
                    Where-Object { $_.LastWriteTimeUtc -ge $started -and ($_.Name -match '^java[-_.]' -or ($sys -and $_.Name -like 'JetsamEvent-*')) } |
                    ForEach-Object { Copy-Item -LiteralPath $_.FullName -Destination $dir -ErrorAction SilentlyContinue }
                }
              }
            }).AddArgument($outputBase).AddArgument($dir).AddArgument($started).AddArgument($sampleFile).AddArgument($IsMacOS)
            $h = $ps.BeginInvoke()
            if ($h.AsyncWaitHandle.WaitOne(30000)) { $null = $ps.EndInvoke($h); $ps.Dispose() }
            else { $null = $ps.BeginStop($null, $null) }
          }
        } catch {}
      }
      exit $code
    }

    $dir = Join-Path $OutDir "attempt$attempt"
    New-Item -ItemType Directory -Force $dir | Out-Null
    Write-Output "::warning::bazel ran past $Minutes minutes (attempt $attempt); saving a thread dump"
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
} finally {
  try {
    if ($sampler -and -not $sampler.HasExited) { $sampler.Kill($true); $null = $sampler.WaitForExit(2000) }
    if ($sampleFile) { Remove-Item -LiteralPath $sampleFile -Force -ErrorAction SilentlyContinue }
  } catch {}
}
Write-Output "::error::bazel timed out after $attempts attempt(s)"
exit 1
