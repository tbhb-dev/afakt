#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# start.sh RUN REPO SECONDS MODEL EFFORT RUN_SCRIPT
# Reads the brief on stdin and prints the copied commit and subject.
set -eu
run=$1 repo=$2 seconds=$3 model=$4 effort=$5 script=$6
shift 6
for tool in git setsid claude; do
  command -v "$tool" >/dev/null && continue
  echo "the image has no $tool" >&2
  exit 127
done
mkdir "$run"
cat >"$run/brief"
printf '%s\n' "$script" >"$run/run.sh"
: >"$run/stream.jsonl"
cd "$repo"
base=$(git rev-parse --verify HEAD)
git log -1 --no-walk --format='%H %s' "$base"

# The second setsid forks because the first makes it a group leader.
# Starting it as a background job would make it inherit ignored INT and QUIT.
setsid setsid sh "$run/run.sh" "$run" "$repo" "$base" "$seconds" "$model" "$effort" "$@" \
  </dev/null >"$run/run.log" 2>&1
tries=0
until [ -s "$run/pid" ]; do
  tries=$((tries + 1))
  [ "$tries" -le 50 ] || {
    echo "the run didn't start" >&2
    exit 1
  }
  sleep 0.1
done
