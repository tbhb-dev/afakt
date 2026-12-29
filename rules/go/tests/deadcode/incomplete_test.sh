#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless deadcode.sh fails without a report when deadcode crashes, and
# still writes one for a finding. A stand-in crashes and finds.
#
# Usage: incomplete_test.sh DEADCODE_SH

set -euo pipefail

script=$PWD/$1
work=$TEST_TMPDIR/work
mkdir -p "$work/go/bin"
cd "$work"

printf '%s\n' stand_in driver driver_config go/bin/go findings >params
cat >stand_in <<'STAND_IN'
#!/usr/bin/env bash
if [[ -e $GOPACKAGESDRIVER_ROOT/crash ]]; then
  echo "fatal error: concurrent map read and map write" >&2
  exit 2
fi
echo "$GOPACKAGESDRIVER_ROOT/a.go:3:6: unreachable func: Dead"
STAND_IN
chmod +x stand_in

fail() {
  echo "FAIL: $1" >&2
  cat log >&2
  exit 1
}

touch crash
! "$BASH" "$script" @params >log 2>&1 || fail "the script passed, and Bazel would cache its report"
[[ ! -e findings ]] || fail "the script left a report"
grep -q '^deadcode did not complete: exit status 2$' log || fail "no reason given"
grep -q '^fatal error: concurrent map' log || fail "deadcode's own words are missing"
rm crash

"$BASH" "$script" @params >log 2>&1 || fail "the script failed for a finding"
[[ "$(<findings)" == "a.go:3:6: unreachable func: Dead" ]] || fail "wrong report: $(<findings)"
