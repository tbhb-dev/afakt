#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# shellcheck disable=SC2312 # A failed pipe stage fails the script by pipefail.

# What vendor.sh uses to copy the repository and to compare vendor/ with its copy.

# copy_repo SOURCE DEST: the tracked files, without the checkout's own folders.
# Only the top level is left out, so a vendored file named bazel-extra.go stays.
copy_repo() {
  tar -C "$1" --anchored --exclude=./.git --exclude='./bazel-*' --exclude='./.bazel-*' \
    --exclude=./.worktrees -cf - . | tar -C "$2" -xf -
}

# describe DIR: what git tracks besides the contents of a file, its links and its
# executable bit. `diff -r` sees neither.
describe() {
  (
    cd "$1"
    {
      find . -type l | while IFS= read -r link; do printf 'link %s -> %s\n' "$link" "$(readlink "$link")"; done
      find . -type f -perm -u+x | sed 's/^/exec /'
    } | LC_ALL=C sort
  )
}
