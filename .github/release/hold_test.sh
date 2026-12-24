#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks hold.sh with a stand-in clock and a sleep that only takes notes.
set -euo pipefail

script="$PWD/.github/release/hold.sh"
dir=$(mktemp -d "${TEST_TMPDIR:?}/hold.XXXXXX")
trap 'rm -rf "$dir"' EXIT
export SLEPT=$dir/slept
cat >"$dir/date" <<'STUB'
#!/usr/bin/env bash
echo "$NOW"
STUB
cat >"$dir/sleep" <<'STUB'
#!/usr/bin/env bash
echo "$1" >>"$SLEPT"
STUB
chmod +x "$dir/date" "$dir/sleep"

# check NOW WANT: how long a run that began at 1000 waits.
check() {
  : >"$SLEPT"
  NOW=$1 PATH="$dir:$PATH" "$script" 1000
  diff -u <(printf '%s' "$2") <(printf '%s' "$(<"$SLEPT")")
}
check 1300 900
check 2199 1
check 2200 ''
check 5000 ''
# Without the time, it fails and doesn't guess one.
if "$script" ''; then exit 1; fi
echo 'hold: every wait matched'
