#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# What vendor.sh uses to copy the repository and to compare vendor/ with its copy.

# copy_repo SOURCE DEST: the tracked files, without the checkout's own folders.
# Only the top level is left out, so a vendored file named bazel-extra.go stays.
copy_repo() {
  local archive
  archive=$(mktemp "${TEST_TMPDIR:?}/copy.XXXXXX")
  tar -C "$1" --anchored --exclude=./.git --exclude='./bazel-*' --exclude='./.bazel-*' \
    --exclude=./.worktrees -cf "$archive" .
  tar -C "$2" -xf "$archive"
  rm -f "$archive"
}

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
