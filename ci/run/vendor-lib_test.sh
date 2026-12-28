#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks the copy and the comparison of vendor.sh on small folders.
set -euo pipefail
source ci/run/vendor-lib.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/lib.XXXXXX")

# The copy leaves out the checkout's folders at the top, and nothing nested.
src=$scratch/src
mkdir -p "$src/.git" "$src/.worktrees/w" "$src/bazel-out" "$src/.bazel-testlogs" \
  "$src/vendor/example.org/m/bazel-sub" "$src/vendor/example.org/m/.bazel-x"
touch "$src/.git/a" "$src/bazel-out/a" "$src/.worktrees/w/a" "$src/.bazel-testlogs/a" \
  "$src/bazel-bin" "$src/vendor/example.org/m/bazel-extra.go" \
  "$src/vendor/example.org/m/bazel-sub/a.go" "$src/vendor/example.org/m/.bazel-x/b.go"
dest=$scratch/dest
mkdir "$dest"
copy_repo "$src" "$dest"
(cd "$dest" && find . \( -type f -o -type l \) >"$scratch/copied.unsorted")
LC_ALL=C sort "$scratch/copied.unsorted" >"$scratch/copied"
printf '%s\n' ./vendor/example.org/m/.bazel-x/b.go ./vendor/example.org/m/bazel-extra.go \
  ./vendor/example.org/m/bazel-sub/a.go >"$scratch/want"
diff "$scratch/want" "$scratch/copied"

# same A B WANT: whether describe gives the same lines for the two folders.
same() {
  local got=no
  describe "$1" >"$scratch/first"
  describe "$2" >"$scratch/second"
  ! cmp -s "$scratch/first" "$scratch/second" || got=yes
  [[ $got == "$3" ]] || { echo "$4" >&2 && exit 1; }
}
mkdir "$scratch/a" "$scratch/b"
touch "$scratch/a/f" "$scratch/b/f"
same "$scratch/a" "$scratch/b" yes "equal folders differ"
chmod +x "$scratch/b/f"
same "$scratch/a" "$scratch/b" no "an executable bit passed"
chmod -x "$scratch/b/f"
ln -s f "$scratch/b/link"
same "$scratch/a" "$scratch/b" no "a link passed"
rm "$scratch/b/link"
ln -s f "$scratch/a/link"
ln -s g "$scratch/b/link"
same "$scratch/a" "$scratch/b" no "another link target passed"
chmod +x "$scratch/a/f"
copy_repo "$scratch/a" "$scratch/dest"
same "$scratch/a" "$scratch/dest" yes "the copy lost a link or a mode"
