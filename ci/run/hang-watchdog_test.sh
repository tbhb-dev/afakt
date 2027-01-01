#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs hang-watchdog.ps1 with stand-ins for Bazel and jcmd. GitHub's Linux
# runners have PowerShell, and most other computers don't.
set -euo pipefail

if ! command -v pwsh >/dev/null; then
  echo "skipped: no PowerShell"
  exit 0
fi

export HANG_CHECK_SECONDS=1 HOME=$TEST_TMPDIR JAVA_HOME=$TEST_TMPDIR RUNNER_TEMP=$TEST_TMPDIR PATH=$TEST_TMPDIR:$PATH
mkdir -p "$TEST_TMPDIR/bin" "$TEST_TMPDIR/server"
# No process has this ID, so the script has no server to end.
echo 999999999 >"$TEST_TMPDIR/server/server.pid.txt"
cat >"$TEST_TMPDIR/bazel" <<'EOF'
#!/bin/sh
if [ "$1" = info ]; then echo "$JAVA_HOME"; exit; fi
echo started >>"$JAVA_HOME/clients"
case $CLIENT in
hangs) exec sleep 120 ;;
retry)
  if [ "$(wc -l <"$JAVA_HOME/clients")" -eq 1 ]; then exec sleep 120; fi
  for pidfile in "$JAVA_HOME/server/server.pid.txt" "$JAVA_HOME/child.pid"; do
    pid=$(cat "$pidfile")
    if [ -r "/proc/$pid/stat" ] && ! grep -q ') Z ' "/proc/$pid/stat"; then
      echo "process $pid from $pidfile is still running" >&2
      exit 9
    fi
  done
  exit 0
  ;;
lost) exit 37 ;;
*) exit 7 ;;
esac
EOF
cat >"$TEST_TMPDIR/bin/jcmd" <<'EOF'
#!/bin/sh
echo "\"$THREAD\" #1 daemon"
EOF
chmod +x "$TEST_TMPDIR/bazel" "$TEST_TMPDIR/bin/jcmd"

# Check the exit status and how many clients the script started. The command
# ends like the one that GitHub makes of a step.
check() {
  local got=0 clients
  : >"$TEST_TMPDIR/clients"
  # shellcheck disable=SC2016 # PowerShell expands these.
  CLIENT=$1 THREAD=$2 timeout 40 pwsh -NoProfile -Command \
    'ci/run/hang-watchdog.ps1 -Minutes 5 -OutDir "$env:JAVA_HOME/out" -- test --config=ci; exit $LASTEXITCODE' \
    >"$TEST_TMPDIR/log" 2>&1 || got=$?
  clients=$(wc -l <"$TEST_TMPDIR/clients")
  echo "client $1, thread $2: status $got, clients $clients"
  if [[ $got != "$3" || $clients -ne $4 ]]; then
    cat "$TEST_TMPDIR/log"
    exit 1
  fi
}
echo connection >"$TEST_TMPDIR/server-memory.log"
check ends idle-server-tasks-0 7 1
[[ ! -e $TEST_TMPDIR/out ]]
# The client lost a server that still works on the command.
check lost command 37 1
grep -q command "$TEST_TMPDIR/out/lost-connection/jcmd-threads.txt"
grep -q connection "$TEST_TMPDIR/out/lost-connection/server-memory.log"
check hangs idle-server-tasks-0 1 2
grep -q "didn't end after its server finished" "$TEST_TMPDIR/log"
grep -q idle-server-tasks "$TEST_TMPDIR/out/attempt2/jcmd-threads.txt"
grep -q connection "$TEST_TMPDIR/out/attempt2/server-memory.log"
# timeout ends this one with status 124, because a busy server may take long.
check hangs command 124 1

# A live server and its child are killed and gone before the retry starts.
rm -f "$TEST_TMPDIR/child.pid"
(
  sh -c 'sleep 120 & echo "$!" >"$1"; wait' _ "$TEST_TMPDIR/child.pid" &
  echo "$!" >"$TEST_TMPDIR/server/server.pid.txt"
)
for _ in $(seq 1 40); do
  [[ -s $TEST_TMPDIR/child.pid ]] && break
  sleep 0.05
done
[[ -s $TEST_TMPDIR/child.pid ]]
check retry idle-server-tasks-0 0 2

# Get-ProcessTreeIds finds descendants, and Wait-ProcessExit waits until a
# process exits or stops at its own time limit.
timeout 30 pwsh -NoProfile -NonInteractive -Command - <<'EOF'
$ErrorActionPreference = 'Stop'
$tokens = $null; $errs = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile(
  (Resolve-Path 'ci/run/hang-watchdog.ps1').Path, [ref]$tokens, [ref]$errs)
if ($errs.Count -gt 0) { throw "parse errors: $errs" }
foreach ($name in @('Get-ChildMap', 'Get-ProcessTreeIds', 'Wait-ProcessExit')) {
  $fn = $ast.Find({
    $args[0] -is [System.Management.Automation.Language.FunctionDefinitionAst] -and
    $args[0].Name -eq $name
  }, $true)
  if (-not $fn) { throw "$name not found" }
  Invoke-Expression $fn.Extent.Text
}

$childFile = Join-Path $env:JAVA_HOME 'tree-child.pid'
$parent = Start-Process sh -ArgumentList '-c', "sleep 30 & echo `$! > `"$childFile`"; wait" -NoNewWindow -PassThru
try {
  $childText = ''
  for ($i = 0; $i -lt 40 -and -not $childText; $i++) {
    Start-Sleep -Milliseconds 50
    $raw = Get-Content -LiteralPath $childFile -TotalCount 1 -ErrorAction SilentlyContinue
    if ($raw) { $childText = "$raw".Trim() }
  }
  $childPid = [int]$childText
  $tree = @(Get-ProcessTreeIds @([int]$parent.Id))
  if ($tree -notcontains [int]$parent.Id -or $tree -notcontains $childPid) {
    throw "tree ($($tree -join ',')) missing $($parent.Id) or $childPid"
  }
} finally {
  if (-not $parent.HasExited) { $parent.Kill($true) }
  $parent.Dispose()
}

$short = Start-Process sleep -ArgumentList 2 -NoNewWindow -PassThru
try {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  $left = @(Wait-ProcessExit @($short) 10)
  $sw.Stop()
  if ($left.Count -ne 0 -or -not $short.HasExited -or $sw.Elapsed.TotalSeconds -lt 1.5) {
    throw "expected exit wait: left=$($left -join ',') exited=$($short.HasExited) elapsed=$($sw.Elapsed.TotalSeconds)"
  }
} finally {
  if (-not $short.HasExited) { $short.Kill() }
  $short.Dispose()
}

$stuck = Start-Process sleep -ArgumentList 30 -NoNewWindow -PassThru
try {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  $left = @(Wait-ProcessExit @($stuck) 1)
  $sw.Stop()
  if ($left.Count -ne 1 -or $left[0] -ne $stuck.Id -or $stuck.HasExited -or $sw.Elapsed.TotalSeconds -gt 5) {
    throw "expected bounded wait: left=$($left -join ',') exited=$($stuck.HasExited) elapsed=$($sw.Elapsed.TotalSeconds)"
  }
} finally {
  if (-not $stuck.HasExited) { $stuck.Kill() }
  $stuck.Dispose()
}
EOF
