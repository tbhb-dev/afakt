#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

fixtures=$(dirname "$TEST_SRCDIR/$FIXTURE_RLOCATIONPATH")

# scan TARGET: prints each finding as FILE:LINE RULE. The scan finds its files
# from the folder that it starts in, so this script never changes its own.
scan() {
  local output status=0
  output=$("$TEST_SRCDIR/$1" 2>&1) || status=$?
  printf '%s\n' "$output" >&2
  if [[ $status != 1 ]]; then
    echo "the scan exited with $status instead of 1" >&2
    return 1
  fi
  sed -nE 's|^.*/([^/:]+:[0-9]+):[0-9]+: [a-z]+\[([a-z0-9-]+)\].*|\1 \2|p' <<<"$output" | LC_ALL=C sort
}

# In exceptions.go, a comment can't name its own finding, so they stand here.
expected=$(
  cd "$fixtures"
  {
    grep -Hn '// want ' ./*.go | sed -E 's|^\./([^:]+:[0-9]+):.*// want (.*)$|\1 \2|'
    cat <<'FINDINGS'
exceptions.go:19 fault-handling-reason
exceptions.go:26 fault-handling-reason
exceptions.go:33 fault-handling-reason
exceptions.go:40 fault-handling-reason
exceptions.go:40 no-suppress-all
exceptions.go:47 fault-handling-reason
exceptions.go:54 fault-handling-reason
exceptions.go:67 fault-handling-003
FINDINGS
  } | LC_ALL=C sort
)
found=$(scan "$SCAN_RLOCATIONPATH")
diff <(echo "$expected") <(echo "$found")

# Only the exceptions that match nothing make a difference: one that the code
# doesn't need, and one with a misspelled rule.
expected=$(
  printf '%s\n' "$expected" \
    'exceptions.go:61 unused-suppression' 'exceptions.go:66 unused-suppression' | LC_ALL=C sort
)
found=$(scan "$UNUSED_RLOCATIONPATH")
diff <(echo "$expected") <(echo "$found")
