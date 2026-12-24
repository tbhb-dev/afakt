#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Waits until 20 minutes after STARTED, in seconds since the Unix epoch. The next
# release can't start before, because this one's run isn't over.
set -euo pipefail

started=${1:?usage: hold.sh STARTED}
now=$(date +%s)
left=$((started + 20 * 60 - now))
if ((left > 0)); then
  echo "hold: the next release can start in $left seconds"
  sleep "$left"
else
  echo 'hold: the run took 20 minutes or longer; nothing to wait for'
fi
