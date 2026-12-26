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
    '.github/hang-watchdog.ps1 -Minutes 5 -OutDir "$env:JAVA_HOME/out" -- test --config=ci; exit $LASTEXITCODE' \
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
