#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# What vendor.sh uses to compare two vendor/ folders.

# describe DIR: what git tracks besides the contents of a file, its links and its
# executable bit. `diff -r` sees neither. The lines come out sorted.
# Send its output to a file: inside $(...), Bash goes on after a failure.
describe() {
  local dir=$1 names lines entry target
  names=$(mktemp "${TEST_TMPDIR:?}/names.XXXXXX")
  lines=$(mktemp "${TEST_TMPDIR:?}/lines.XXXXXX")
  (
    cd "$dir" || exit 1
    find . -type l >"$names"
    while IFS= read -r entry; do
      target=$(readlink "$entry")
      printf 'link %s -> %s\n' "$entry" "$target"
    done <"$names" >"$lines"
    find . -type f -perm -u+x >"$names"
    while IFS= read -r entry; do
      printf 'exec %s\n' "$entry"
    done <"$names" >>"$lines"
  )
  LC_ALL=C sort "$lines"
  rm -f "$names" "$lines"
}
