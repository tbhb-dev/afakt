#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails when a go fix report holds a diff. Generated from go_fix_test.sh.tpl
# by a go_fix_test rule; the @@NAME@@ marker is filled in at analysis time.

set -euo pipefail

manifest=@@MANIFEST@@
status=0 count=0 seen=''
while IFS= read -r report; do
  count=$((count + 1))
  [[ -s $report ]] || continue
  status=1
  # A library and its test report a file of the library alike.
  sum=$(cksum <"$report")
  [[ $seen == *"|$sum|"* ]] || cat "$report"
  seen+="|$sum|"
done <"$manifest"
if ((status != 0)); then
  echo "go_fix_test: FAIL: Go code needs modernization (diff above)" >&2
  exit 1
fi
echo "go_fix_test: ok: $count checked reports, no fixes needed"
