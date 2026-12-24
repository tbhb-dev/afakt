#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs vale.sh with the real Vale on a tree with one planted alert at a time,
# because Vale chooses by itself which files of a folder it reads.

set -euo pipefail

vale_sh="$PWD/$1"
PATH="$(dirname "$PWD/$2"):$PATH"
export PATH XDG_CACHE_HOME="$TEST_TMPDIR/cache"
mkdir -p "$XDG_CACHE_HOME/vale"
touch "$XDG_CACHE_HOME/vale/words.txt" "$XDG_CACHE_HOME/vale/accept.txt"
tree="$TEST_TMPDIR/tree"
output="$TEST_TMPDIR/output"

# Plants an alert in the file $1, and runs the check with the other arguments.
check() {
  local planted=$1
  shift
  rm -rf "$tree" "$TEST_TMPDIR/scratch"
  mkdir -p "$tree/styles/Test" "$tree/$(dirname "$planted")" "$TEST_TMPDIR/scratch"
  cd "$tree"
  printf '%s\n' 'extends: existence' 'message: planted' 'level: error' 'tokens: [forbidden]' >styles/Test/Word.yml
  # The YAML section applies only when Vale sees the path from the root.
  printf '%s\n' 'StylesPath = styles' '[*.{md,txt}]' 'BasedOnStyles = Test' \
    '[docs/records/*.yaml]' 'BasedOnStyles = Test' >vale.ini
  echo "A clean page." >clean.md
  echo "1 $planted" >baseline.txt
  echo "A forbidden." >"$planted"
  TEST_TMPDIR="$TEST_TMPDIR/scratch" "$vale_sh" vale.ini "$@" \
    --include '*.md' --include 'docs/records/*.yaml' >"$output" 2>&1
}

fail() {
  echo "FAIL: $1" >&2
  cat "$output" >&2
  exit 1
}

for planted in top.md docs/a/b/nested.md .hidden/page.md docs/.hidden/page.md docs/records/record.yaml; do
  ! check "$planted" || fail "the check passed with an alert in $planted"
  grep -qxF "$planted:1:3:Test.Word:planted" "$output" || fail "the check didn't name $planted"
  check "$planted" --baseline baseline.txt || fail "the check failed with $planted in the baseline"
  grep -qxF "vale: 1 alerts in 2 files" "$output" || fail "the check didn't count the alert in $planted"
done

# No pattern matches these.
for planted in docs/notes.txt styles/Test/readme.txt; do
  check "$planted" || fail "the check read $planted"
  grep -qxF "vale: 0 alerts in 1 files" "$output" || fail "the check counted $planted"
done

# Vale doesn't walk into this folder, so the check has to say so.
! check node_modules/page.md || fail "the check passed without reading node_modules/page.md"
grep -qxF "node_modules/page.md" "$output" || fail "the check didn't name node_modules/page.md"
