#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Keeps what may show why Bazel's client loses its server on a macOS runner
# (tbhb-dev/afakt#1805). Bazel then says that the server terminated, but it often
# still runs.
#
#   keep-crash.sh watch   Record the memory and the client's connection every 10
#                         seconds, until the job ends.
#   keep-crash.sh save    Save the evidence, unless the server still runs.
#
# Everyone can download the result. Bazel's java.log, a heap dump, or a list of
# processes with their arguments can have tokens in it, so never save those.
# Don't run bazel here: a new server overwrites the log of the crashed one.
set -euo pipefail

server=$HOME/.bazel/server
memory=$RUNNER_TEMP/server-memory.log
started=$RUNNER_TEMP/server-memory.started
out=$RUNNER_TEMP/bazel-hang/crash
reports=${SYSTEM_REPORTS:-/Library/Logs/DiagnosticReports}

case $1 in
watch)
  touch "$started"
  while sleep "${INTERVAL:-10}"; do
    date -u +%FT%TZ
    vm_stat
    sysctl vm.swapusage kern.ipc.nmbclusters
    # The server's own memory, in KiB. It isn't there before the first command.
    pid=$(cat "$server/server.pid.txt" 2>/dev/null) && ps -o rss= -p "$pid" || true
    # Both ends of the connection between Bazel's client and its server. QR counts
    # the bytes that a process hasn't read, and QS those that wait to be sent.
    lsof -nP -w -a -c bazel -c java -iTCP@127.0.0.1 -iTCP@'[::1]' -Tqs || true
    # Did the system run out of buffers for its connections? The limit is above, in
    # nmbclusters. The denied requests count from the start of the system.
    netstat -m | grep -E 'in use|denied|delayed' || true
  done >"$memory" 2>&1
  ;;
save)
  pid=$(cat "$server/server.pid.txt" 2>/dev/null) || pid=
  if [[ -n $pid ]] && kill -0 "$pid" 2>/dev/null; then
    exit 0
  fi
  echo "::warning::the Bazel server is gone; saving what it left"
  mkdir -p "$out"
  # The report of a fatal error in Java can include environment variables.
  sed '/^Environment Variables:/,/^$/d' "$server/jvm.out" >"$out/jvm.out" || true
  cp "$memory" "$out/memory.log" || true
  find "$reports" "$HOME/Library/Logs/DiagnosticReports" -maxdepth 1 -type f -newer "$started" \
    \( -name 'JetsamEvent-*' -o -name 'java[-_]*' \) -exec cp {} "$out/" \; || true
  # The kernel says here which process it ended for lack of memory.
  log show --last 40m --predicate 'process == "kernel" AND eventMessage CONTAINS "memorystatus"' \
    >"$out/kernel.log" || true
  ;;
*)
  echo "usage: keep-crash.sh watch|save" >&2
  exit 2
  ;;
esac
