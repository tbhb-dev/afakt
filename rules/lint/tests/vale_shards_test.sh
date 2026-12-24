#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs vale.sh as Bazel runs the parts of a sharded test. The stand-in for
# Vale records the files that it gets, and prints an alert for each one that
# has the word "alert".

set -euo pipefail

vale_sh="$PWD/$1"
export XDG_CACHE_HOME="$TEST_TMPDIR/cache" READ_LOG="$TEST_TMPDIR/read"
mkdir -p "$XDG_CACHE_HOME/vale" "$TEST_TMPDIR/bin" "$TEST_TMPDIR/tree"
touch "$XDG_CACHE_HOME/vale/words.txt" "$XDG_CACHE_HOME/vale/accept.txt"
cat >"$TEST_TMPDIR/bin/vale" <<'STUB'
#!/usr/bin/env bash
shift 2
printf '%s\n' "$@" >>"$READ_LOG"
! grep -Hn alert "$@" | sed 's/alert/1:a.Rule:alert/' | grep .
STUB
chmod +x "$TEST_TMPDIR/bin/vale"
export PATH="$TEST_TMPDIR/bin:$PATH"
cd "$TEST_TMPDIR/tree"
echo 'StylesPath = styles' >vale.ini

# Runs three parts, and leaves the number that failed in $failed.
run_parts() {
  local index
  failed=0
  : >"$READ_LOG"
  : >"$TEST_TMPDIR/output"
  for index in 0 1 2; do
    rm -f "$TEST_TMPDIR/status"
    TEST_TOTAL_SHARDS=3 TEST_SHARD_INDEX=$index TEST_SHARD_STATUS_FILE="$TEST_TMPDIR/status" \
      "$vale_sh" vale.ini "$@" >>"$TEST_TMPDIR/output" 2>&1 || failed=$((failed + 1))
  done
}

fail() {
  echo "FAIL: $1" >&2
  cat "$TEST_TMPDIR/output" >&2
  exit 1
}

run_parts --include '*.md'
((failed == 3)) || fail "$failed of 3 parts failed without any file"

pages=(a.md b.md c.md d.md e.md)
echo text >a.md
run_parts --include '*.md'
((failed == 0)) || fail "$failed parts failed with one file for three parts"
[[ -e $TEST_TMPDIR/status ]] || fail "a part without a file didn't touch the status file"

for planted in "${pages[@]}"; do
  for page in "${pages[@]}"; do echo text >"$page"; done
  echo alert >"$planted"
  run_parts --include '*.md'
  ((failed == 1)) || fail "$failed parts failed with an alert in $planted"
  sort "$READ_LOG" | diff - <(printf '%s\n' "${pages[@]}") || fail "the parts didn't read each file once"

  # The alert is in the baseline now, so every part passes and has nothing to say.
  echo "1 $planted" >baseline.txt
  run_parts --baseline baseline.txt --include '*.md'
  ((failed == 0)) || fail "$failed parts failed with $planted in the baseline"
  ! grep baseline "$TEST_TMPDIR/output" || fail "a part reported $planted, which another part reads"
done
