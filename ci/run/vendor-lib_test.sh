#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks the comparison of vendor.sh on small folders.
set -euo pipefail
source ci/run/vendor-lib.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/lib.XXXXXX")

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
