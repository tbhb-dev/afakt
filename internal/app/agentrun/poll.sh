#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# poll.sh RUN OFFSET LIMIT: emits the state, then part of the transcript.
set -eu
cd "$1"
# An ended state means the transcript is already complete.
if [ ! -e report ] && pid=$(cat pid 2>/dev/null) &&
  [ "$pid" -gt 1 ] 2>/dev/null && kill -0 "$pid" 2>/dev/null; then
  echo running
elif [ -e report ]; then
  echo ended
else
  echo gone
fi
# head may close the pipe at the requested limit, giving tail SIGPIPE.
# shellcheck disable=SC2312
tail -c "+$(($2 + 1))" stream.jsonl | head -c "$3"
