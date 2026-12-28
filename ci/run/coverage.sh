#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
af="$PWD/$1"

cd "$GITHUB_WORKSPACE"
if git diff --quiet "${BASE_SHA:?}" "$GITHUB_SHA" -- '*.go' ':!vendor'; then
  exit 0
fi
# The tests that ran before this one wrote a profile each. Without one, the check would pass
# on nothing, so it fails.
logs=$(readlink -f .bazel-testlogs)
[[ -d $logs ]] || {
  echo "coverage: no test logs at $logs" >&2
  exit 1
}
find "$logs/" -name go.cover -exec cat {} + >"$TEST_TMPDIR/go.cover"
if [[ ! -s $TEST_TMPDIR/go.cover ]]; then
  echo "coverage: no go.cover profile under $logs" >&2
  exit 1
fi
"$af" pr coverage "$BASE_SHA" "$TEST_TMPDIR/go.cover"
