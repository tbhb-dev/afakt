#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless golangci_lint.sh fails without a report when golangci-lint
# crashes or rejects its config, and still writes one for a finding. A stand-in
# crashes and finds; the config goes to golangci-lint itself. Only the known
# crash makes the script run the tool once more.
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
# Run N fails with line N of `failures`, after it wrote a report of its own.
# Without one, it finds an issue, or writes nothing if `silent` exists.
cat >stand_in <<'STAND_IN'
#!/usr/bin/env bash
cd "$GOPACKAGESDRIVER_ROOT"
for arg; do
  [[ $arg != --output.json.path=* ]] || out=${arg#*=}
done
echo "$*" >>runs
failure=$(sed -n "$(grep -c '' runs)p" failures)
[[ -n $failure || ! -e silent ]] || exit 0
text=${failure:+from a crashed run}
echo '{"Issues":[{"FromLinter":"errcheck","Text":"'"${text:-unchecked}"'","Pos":{"Filename":"a.go","Line":3,"Column":2}}],"Report":{}}' >"$out"
if [[ -n $failure ]]; then
  echo "$failure" >&2
  exit 2
fi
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
  grep -q '^report: golangci-lint did not complete: ' log || fail "no reason given"
  grep -qF "$1" log || fail "golangci-lint's own words are missing: $1"
}

# stand_in_fails LINE... sets what the next runs of the stand-in fail with.
stand_in_fails() {
  rm -f runs silent
  printf '%s\n' "$@" >failures
}

# ran N expects N runs of the stand-in, all with the same arguments.
ran() {
  seen=$(uniq -c runs | awk '{ print $1 }') # One line for each set of arguments.
  [[ $seen == "$1" ]] || fail "not $1 runs with the same arguments"
}

# found expects a report with exactly the stand-in's finding.
found() {
  lint stand_in good.yml || fail "the script failed for a finding"
  [[ "$(<findings)" == "a.go:3:2: unchecked (errcheck)" ]] || fail "wrong report: $(<findings)"
}

read_write="fatal error: concurrent map read and map write"
iteration_write="fatal error: concurrent map iteration and map write"
writes="fatal error: concurrent map writes"
for crash in "$read_write" "$iteration_write" "$writes"; do
  stand_in_fails "$crash"
  found
  ran 2
  grep -q 'crashed on a concurrent map access, running it once more' log || fail "the second run isn't told"
done

stand_in_fails "$read_write" "$writes" "$read_write"
incomplete "$writes" stand_in good.yml
ran 2

# The second run writes no report, so the crashed run's must be gone.
stand_in_fails "$read_write"
touch silent
incomplete "issues.json" stand_in good.yml
ran 2

# Another error, and the crash's words inside another line.
for other in "fatal error: all goroutines are asleep - deadlock!" "level=error msg=\"$writes\""; do
  stand_in_fails "$other"
  incomplete "$other" stand_in good.yml
  ran 1
done

stand_in_fails ""
found
ran 1
incomplete nosuchlinter "$golangci_lint" broken.yml
