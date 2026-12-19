# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs one Bazel command with a time limit, for the Windows binary job.
# Bazel's own workspace status action sometimes never finishes on
# windows-latest, even after the test passed (main run 50440387715).
# Past the limit this saves a thread dump of the Bazel server and the
# server log under OutDir, kills Bazel, and tries once more. A second
# hang fails. A command that ends by itself, pass or fail, returns its
# own exit code with no retry.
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
$jcmd = Join-Path "$env:JAVA_HOME" 'bin\jcmd.exe'
if (-not (Test-Path $jcmd)) { $jcmd = (Get-Command jcmd -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source }
# Read this now: once a command hangs, bazel info waits behind it.
$outputBase = (& $bazel info output_base).Trim()

for ($attempt = 1; $attempt -le 2; $attempt++) {
  $client = Start-Process -FilePath $bazel -ArgumentList $BazelArgs -NoNewWindow -PassThru
  # Windows PowerShell keeps ExitCode only if the handle is opened at once.
  $null = $client.Handle
  if ($client.WaitForExit($Minutes * 60000)) { exit $client.ExitCode }

  $dir = Join-Path $OutDir "attempt$attempt"
  New-Item -ItemType Directory -Force $dir | Out-Null
  Write-Output "::warning::bazel ran past $Minutes minutes (attempt $attempt); saving a thread dump"
  $serverPid = (Get-Content "$outputBase\server\server.pid.txt").Trim()
  # A failed copy or kill must not stop the retry.
  & {
    $ErrorActionPreference = 'Continue'
    & $jcmd $serverPid Thread.print -l *> "$dir\jcmd-threads.txt"
    Copy-Item "$outputBase\java.log*" $dir
    # Dumps that --experimental_enable_thread_dump wrote, in case jcmd failed.
    Copy-Item -Recurse "$outputBase\server\thread_dumps" $dir -ErrorAction SilentlyContinue
    # The bazel client waits behind the stuck command, so kill both process
    # trees: the server's holds the stuck action.
    cmd /c "taskkill /T /F /PID $serverPid >nul 2>&1 & taskkill /T /F /PID $($client.Id) >nul 2>&1"
  }
  $client.WaitForExit()
}
Write-Output "::error::bazel hung twice; the bazel-hang artifact has both thread dumps"
exit 1
