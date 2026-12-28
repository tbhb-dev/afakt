#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks the copy and the comparison of vendor.sh on small folders.
# shellcheck disable=SC2312 # The masked commands only print what the cases compare.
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
got=$(cd "$dest" && find . -type f -o -type l | LC_ALL=C sort)
want=$(printf '%s\n' ./vendor/example.org/m/.bazel-x/b.go ./vendor/example.org/m/bazel-extra.go \
  ./vendor/example.org/m/bazel-sub/a.go)
[[ $got == "$want" ]] || { printf 'copied:\n%s\nwant:\n%s\n' "$got" "$want" >&2 && exit 1; }

# describe sees a link and the executable bit, and a copy keeps them.
mkdir "$scratch/a" "$scratch/b"
touch "$scratch/a/f" "$scratch/b/f"
[[ $(describe "$scratch/a") == "$(describe "$scratch/b")" ]]
chmod +x "$scratch/b/f"
[[ $(describe "$scratch/a") != "$(describe "$scratch/b")" ]] || { echo "an executable bit passed" >&2 && exit 1; }
chmod -x "$scratch/b/f"
ln -s f "$scratch/b/link"
[[ $(describe "$scratch/a") != "$(describe "$scratch/b")" ]] || { echo "a link passed" >&2 && exit 1; }
rm "$scratch/b/link"
ln -s f "$scratch/a/link"
ln -s g "$scratch/b/link"
[[ $(describe "$scratch/a") != "$(describe "$scratch/b")" ]] || { echo "another link target passed" >&2 && exit 1; }
chmod +x "$scratch/a/f"
copy_repo "$scratch/a" "$scratch/dest"
[[ $(describe "$scratch/a") == "$(describe "$scratch/dest")" ]] || { echo "the copy lost a link or a mode" >&2 && exit 1; }
