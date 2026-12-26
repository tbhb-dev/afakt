#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# run.sh RUN REPO BASE SECONDS MODEL EFFORT
set -eu
run=$1 repo=$2 seconds=$4 model=$5 effort=$6
cd "$repo"
echo "$$" >"$run/pid"
trap 'rm -f "$run/report.new"' 0

end_group() {
  # Linux PIDs have at most seven digits. Check before passing a group to kill.
  case "$1" in
  '' | *[!0-9]* | 0* | 1 | ????????*) return 0 ;;
  esac
  kill -TERM "-$1" 2>/dev/null || return 0
  grace=0
  while [ "$grace" -lt 10 ] && kill -0 "-$1" 2>/dev/null; do
    sleep 1
    grace=$((grace + 1))
  done
  kill -KILL "-$1" 2>/dev/null || :
}

watch() {
  while [ ! -s "$run/stop" ] && [ "$seconds" -gt 0 ]; do
    kill -0 "$$" 2>/dev/null || return 0
    sleep 1
    seconds=$((seconds - 1))
  done
  (set -C && echo timed-out >"$run/stop") 2>/dev/null || :
  # The agent may still be opening its streams when a stop arrives.
  until group=$(cat "$run/step" 2>/dev/null) && [ -n "$group" ]; do
    kill -0 "$$" 2>/dev/null || return 0
    sleep 1
  done
  end_group "$group"
}

watch &
watcher=$!

[ -z "$effort" ] || effort="--effort=$effort"
status=0
setsid sh -c 'echo "$$" >"$0" && exec "$@"' "$run/step" \
  claude -p --model "$model" ${effort:+"$effort"} --permission-mode bypassPermissions \
  --output-format stream-json --verbose <"$run/brief" >"$run/stream.jsonl" 2>"$run/stderr" || status=$?

if [ -s "$run/stop" ] && [ -s "$run/step" ]; then
  # A child may still be running after the agent responds to TERM.
  wait "$watcher"
else
  kill "$watcher" 2>/dev/null || :
  wait "$watcher" 2>/dev/null || :
  if group=$(cat "$run/step" 2>/dev/null); then
    end_group "$group"
  fi
fi

echo "agent $status" >"$run/report.new"
if [ -s "$run/stop" ]; then
  reason=$(cat "$run/stop")
  echo "stop $reason" >>"$run/report.new"
fi
mv "$run/report.new" "$run/report"
