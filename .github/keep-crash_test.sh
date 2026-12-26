#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs keep-crash.sh with stand-ins for the commands that only macOS has.
set -euo pipefail

script=$PWD/.github/keep-crash.sh
export HOME=$TEST_TMPDIR/home RUNNER_TEMP=$TEST_TMPDIR/temp SYSTEM_REPORTS=$TEST_TMPDIR/reports
export INTERVAL=0.1 PATH=$TEST_TMPDIR/bin:$PATH
server=$HOME/.bazel/server
crash=$RUNNER_TEMP/bazel-hang/crash
mkdir -p "$server" "$RUNNER_TEMP" "$SYSTEM_REPORTS" "$HOME/Library/Logs/DiagnosticReports" \
  "$TEST_TMPDIR/bin"
for name in vm_stat sysctl log lsof; do
  printf '#!/bin/sh\necho "%s says $*"\n' "$name" >"$TEST_TMPDIR/bin/$name"
  chmod +x "$TEST_TMPDIR/bin/$name"
done

fail() {
  echo "$1" >&2
  exit 1
}

echo old >"$SYSTEM_REPORTS/JetsamEvent-old.ips"
touch -t 202001010000 "$SYSTEM_REPORTS/JetsamEvent-old.ips"
printf 'crashed\nEnvironment Variables:\nTOKEN=secret\n\nend\n' >"$server/jvm.out"
echo TOKEN=secret >"$server/java.log"

"$script" watch &
watcher=$!
sleep 300 &
bazel=$!
trap 'kill "$watcher" "$bazel" 2>/dev/null || true' EXIT
echo "$bazel" >"$server/server.pid.txt"
for ((i = 0; i < 100; i++)); do
  ! grep -q 'lsof says' "$RUNNER_TEMP/server-memory.log" 2>/dev/null || break
  sleep 0.1
done
grep -qE '^ *[0-9]+$' "$RUNNER_TEMP/server-memory.log" || fail "no memory of the server"
grep -q "lsof says" "$RUNNER_TEMP/server-memory.log" || fail "no connection of the client"
grep -q "sysctl says .*kern.ipc.nmbclusters" "$RUNNER_TEMP/server-memory.log" ||
  fail "no limit of the network buffers"

"$script" save
[[ ! -e $crash ]] || fail "saved something while the server runs"

kill "$bazel"
wait "$bazel" 2>/dev/null || true
# A report has to be newer than the start of the watch.
sleep 1
echo new >"$SYSTEM_REPORTS/JetsamEvent-new.ips"
echo other >"$SYSTEM_REPORTS/Safari-new.ips"
echo new >"$HOME/Library/Logs/DiagnosticReports/java-new.ips"
"$script" save

want="JetsamEvent-new.ips java-new.ips jvm.out kernel.log memory.log"
got=$(cd "$crash" && find . -type f | sed 's|^\./||' | LC_ALL=C sort | paste -sd' ' -)
[[ $got == "$want" ]] || fail "saved: $got"
! grep -rq secret "$crash" || fail "saved an environment variable"
kept=$(paste -sd' ' "$crash/jvm.out")
[[ $kept == "crashed end" ]] || fail "lost a part of jvm.out"

# A runner without any of the files gets no error from this step.
rm -r "$server" "$crash" "$SYSTEM_REPORTS"
"$script" save
