#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails when deadcode's report, written by a build action, and the list of known
# dead functions differ. Generated from report_test.sh.tpl; the @@NAME@@ markers
# are filled in at analysis time.

set -euo pipefail

findings=$(awk -v excluded=@@EXCLUDE@@ '
  BEGIN { folders = split(excluded, folder, ":") }
  { sub(/\r$/, "") }
  FILENAME == ARGV[1] {
    if (/^[[:space:]]*$/) reason = 0
    else if (/^#/) reason = reason || /[^#[:space:]]/
    else {
      if (!reason) print $0 ": give a reason above it in the list"
      if ($0 in known) print $0 ": listed twice"
      known[$0]
    }
    next
  }
  !/: unreachable func: / { print; broken = 1; next }
  {
    file = name = $0
    sub(/:.*/, "", file)
    sub(/^external\/[^\/]+\//, "", file) # The path in its own repository.
    for (i = 1; i <= folders; i++) if (index(file, folder[i] "/") == 1) next
    sub(/.*: unreachable func: /, "", name)
    found[file " " name]
    if (!((file " " name) in known)) print
  }
  END {
    if (!broken) for (entry in known) if (!(entry in found))
      print entry ": take it off the list, it is in use, gone or excluded"
  }
' @@KNOWN@@ @@REPORT@@)

if [[ -n $findings ]]; then
  count=$(grep -c "" <<<"$findings")
  echo "$findings"
  echo "FAIL: $count findings. Delete a function that nothing reaches," \
    "with its tests. Code for later comes with the change that calls it." >&2
  exit 1
fi
echo "ok: no findings"
