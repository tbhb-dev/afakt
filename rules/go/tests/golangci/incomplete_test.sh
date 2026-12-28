#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless golangci_lint.sh fails without a report when golangci-lint
# crashes or rejects its config, and still writes one for a finding. A stand-in
# crashes and finds; the config goes to golangci-lint itself.
#
# Usage: incomplete_test.sh GOLANGCI_LINT_SH REPORT GOLANGCI_LINT BROKEN_CONFIG

set -euo pipefail

script=$PWD/$1
work=$TEST_TMPDIR/work
mkdir -p "$work/go/bin"
cp "$2" "$3" "$work/"
cp "$4" "$work/broken.yml"
report=$(basename "$2")
golangci_lint=$(basename "$3")
cd "$work"

echo 'version: "2"' >good.yml
printf '%s\n' broken.yml good.yml >mirror_files
echo //pkg >roots
: >driver_config
cat >stand_in <<'STAND_IN'
#!/usr/bin/env bash
if [[ -e $GOPACKAGESDRIVER_ROOT/crash ]]; then
  echo "fatal error: concurrent map read and map write" >&2
  exit 2
fi
for arg; do
  [[ $arg != --output.json.path=* ]] || out=${arg#*=}
done
echo '{"Issues":[{"FromLinter":"errcheck","Text":"unchecked","Pos":{"Filename":"a.go","Line":3,"Column":2}}],"Report":{}}' >"$out"
exit 1
STAND_IN
chmod +x stand_in

fail() {
  echo "FAIL: $1" >&2
  cat log >&2
  exit 1
}

# lint LINTER CONFIG runs the script the way the action does.
lint() {
  rm -f findings
  "$BASH" "$script" "$1" "$report" driver driver_config go/bin/go "$2" "" \
    mirror_files findings . roots 1 linux/amd64/1 >log 2>&1
}

# incomplete WORDS LINTER CONFIG expects a failure that says WORDS.
incomplete() {
  ! lint "$2" "$3" || fail "the script passed, and Bazel would cache its report"
  [[ ! -e findings ]] || fail "the script left a report"
  grep -q '^report: golangci-lint did not complete: exit status' log || fail "no reason given"
  grep -qF "$1" log || fail "golangci-lint's own words are missing: $1"
}

touch crash
incomplete "fatal error: concurrent map read and map write" stand_in good.yml
rm crash
incomplete nosuchlinter "$golangci_lint" broken.yml

lint stand_in good.yml || fail "the script failed for a finding"
[[ "$(<findings)" == "a.go:3:2: unchecked (errcheck)" ]] || fail "wrong report: $(<findings)"
