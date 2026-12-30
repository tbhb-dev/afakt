#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: unused_list_test.sh JOIN_SCRIPT REPORT_TEMPLATE UNUSED_LIST SOURCE_FILE...
# Checks that joining unused.txt and unused/*.txt feeds report_test.sh.tpl
# cleanly: an entry in an area file counts, a stale one fails, a missing reason
# in an area file fails even if the prior file ends with a comment and no
# trailing newline, and duplicates across files fail.
set -euo pipefail

join_script=$1
report_tpl=$2
real_list=$3
shift 3

tmp=$(mktemp -d "${TMPDIR:-/tmp}/unused-list-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

run_check() {
  local known=$1
  local report=$2
  local runner="$tmp/run.sh"
  sed -e "s|@@KNOWN@@|$known|g" -e "s|@@REPORT@@|$report|g" "$report_tpl" >"$runner"
  chmod +x "$runner"
  "$runner"
}

expect_fail() {
  local label=$1
  local pattern=$2
  local known=$3
  local report=$4
  local out="$tmp/out"
  if run_check "$known" "$report" >"$out" 2>&1; then
    echo "FAIL ($label): expected failure matching '$pattern', got exit 0" >&2
    cat "$out" >&2
    exit 1
  fi
  if ! grep -Fq "$pattern" "$out"; then
    echo "FAIL ($label): expected '$pattern' in output:" >&2
    cat "$out" >&2
    exit 1
  fi
}

# 1. An entry in an area file counts.
printf '# Main reason.\ninternal/old/a.go OldFunc\n' >"$tmp/unused.txt"
mkdir "$tmp/unused"
printf '# Area reason.\ninternal/modules/area/b.go AreaFunc\n' >"$tmp/unused/area.txt"
"$join_script" "$tmp/unused.txt" "$tmp/unused/area.txt" >"$tmp/known_ok.txt"
cat >"$tmp/report_ok.txt" <<'EOF'
internal/old/a.go:10:1: unreachable func: OldFunc
internal/modules/area/b.go:20:1: unreachable func: AreaFunc
EOF
run_check "$tmp/known_ok.txt" "$tmp/report_ok.txt" >/dev/null

# 2. A function not on any list still fails.
cat >"$tmp/report_extra.txt" <<'EOF'
internal/old/a.go:10:1: unreachable func: OldFunc
internal/modules/area/b.go:20:1: unreachable func: AreaFunc
internal/modules/area/c.go:30:1: unreachable func: UnlistedFunc
EOF
expect_fail "unlisted" "UnlistedFunc" "$tmp/known_ok.txt" "$tmp/report_extra.txt"

# 3. An entry in an area file that no longer applies fails.
cat >"$tmp/report_stale.txt" <<'EOF'
internal/old/a.go:10:1: unreachable func: OldFunc
EOF
expect_fail "stale" "internal/modules/area/b.go AreaFunc: take it off the list" \
  "$tmp/known_ok.txt" "$tmp/report_stale.txt"

# 4. A comment at the end of one file does not give a reason to the next file,
# even when the first file has no trailing newline.
printf '# Ending comment without newline.' >"$tmp/no_nl.txt"
printf 'internal/modules/area/b.go AreaFunc\n' >"$tmp/no_reason.txt"
"$join_script" "$tmp/no_nl.txt" "$tmp/no_reason.txt" >"$tmp/known_no_reason.txt"
printf 'internal/modules/area/b.go:20:1: unreachable func: AreaFunc\n' >"$tmp/report_area.txt"
expect_fail "no_reason" "internal/modules/area/b.go AreaFunc: give a reason above it in the list" \
  "$tmp/known_no_reason.txt" "$tmp/report_area.txt"

# 5. A duplicate entry across files fails.
printf '# Dup reason.\ninternal/old/a.go OldFunc\n' >"$tmp/unused/dup.txt"
"$join_script" "$tmp/unused.txt" "$tmp/unused/dup.txt" >"$tmp/known_dup.txt"
printf 'internal/old/a.go:10:1: unreachable func: OldFunc\n' >"$tmp/report_old.txt"
expect_fail "duplicate" "internal/old/a.go OldFunc: listed twice" \
  "$tmp/known_dup.txt" "$tmp/report_old.txt"

# 6. The real combined list includes the first entry of unused.txt and each unused/*.txt file.
(($# > 0)) || {
  echo "FAIL (real_list): expected source files" >&2
  exit 1
}
for source_file; do
  first_entry=$(grep -m1 -E '^[^[:space:]#]' "$source_file" || true)
  if [[ -z $first_entry ]]; then
    echo "FAIL (real_list): $source_file has no entries" >&2
    exit 1
  fi
  if ! grep -Fqx "$first_entry" "$real_list"; then
    echo "FAIL (real_list): missing '$first_entry' from $source_file" >&2
    exit 1
  fi
done

echo "ok: unused_list_test passed"
