#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# shellcheck source=images/vm-base/run-tests.sh
source "$(dirname "${BASH_SOURCE[0]}")/run-tests.sh"
dir=$(mktemp -d "${TEST_TMPDIR:-${TMPDIR:-/tmp}}/run-tests.XXXXXX")
trap 'rm -rf "$dir"' EXIT
root=$dir
assets=$dir/assets
mkdir "$dir/pkg" "$assets"
binary=$dir/fake-test
cat >"$binary" <<'BASH'
#!/usr/bin/env bash
set -euo pipefail
[[ $PWD == "$(dirname "$0")/pkg" && -d $AFAKT_VZ_TEST ]]
if [[ $1 == -test.list ]]; then
  [[ $2 == '^Test' ]]
  printf '%s\n' "$TEST_NAMES"
  exit "${LIST_STATUS:-0}"
fi
[[ $1 == -test.v && $2 == -test.timeout=8m ]]
[[ ${3:-} == "${WANT_FILTER:-}" ]]
if [[ ${INTERRUPT:-0} == 1 ]]; then
  trap 'echo "--- PASS: TestInterrupt (0.00s)"; exit 0' INT
  kill -INT "$$"
  exit 1
fi
printf '%s\n' "$TEST_RESULTS"
exit "${CHILD_STATUS:-0}"
BASH
chmod +x "$binary"

export TEST_NAMES=$'TestOne\nTestOneMore\nTestNew' TEST_RESULTS
export WANT_FILTER=
run_case() {
  local want=$1 message=$2
  shift 2
  status=0
  run pkg "$binary" "$@" >"$dir/output" 2>&1
  if [[ $status != "$want" ]] || ! grep -Fq -- "$message" "$dir/output"; then
    printf 'wanted status %s and output containing %s, got status %s\n' "$want" "$message" "$status" >&2
    cat "$dir/output" >&2
    exit 1
  fi
  [[ ! -e $dir/test.log ]]
}

TEST_RESULTS=$'--- PASS: TestOne (0.00s)\n--- PASS: TestOneMore (0.00s)\n--- PASS: TestNew (0.00s)'
run_case 0 '--- PASS: TestNew ' except
TEST_RESULTS=$'--- PASS: TestOneMore (0.00s)\n--- PASS: TestNew (0.00s)'
WANT_FILTER='-test.skip=^(TestOne)$' run_case 0 '--- PASS: TestOneMore ' except TestOne
TEST_RESULTS='--- PASS: TestOne (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run_case 0 '--- PASS: TestOne ' only TestOne
# The second invocation has the same expected name and fails despite the first pass.
TEST_RESULTS='--- PASS: TestOneMore (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run_case 1 'pkg: TestOne did not pass' only TestOne
TEST_RESULTS='--- PASS: TestOne (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run pkg "$binary" only TestOne
[[ $status == 1 ]]

LIST_STATUS=2 run_case 1 'pkg: test discovery failed' except
run_case 1 'pkg: excluded test TestOn was not found' except TestOn
run_case 1 'pkg: no tests selected' except TestOne TestOneMore TestNew
TEST_NAMES='' run_case 1 'pkg: no tests selected' except
run_case 1 'pkg: no tests selected' only
run_case 1 'pkg: unknown test selection mode default' default
TEST_RESULTS=$'--- PASS: TestOne (0.00s)\n--- PASS: TestOneMore (0.00s)'
run_case 1 'pkg: TestNew did not pass' except
TEST_RESULTS=$'--- SKIP: TestOne (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run_case 1 'pkg: a test was skipped' only TestOne
TEST_RESULTS=$'--- PASS: TestOne (0.00s)\n    --- SKIP: TestOne/sub (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run_case 1 'pkg: a test was skipped' only TestOne
TEST_RESULTS=$'    --- PASS: TestOne (0.00s)'
WANT_FILTER='-test.run=^(TestOne)$' run_case 1 'pkg: TestOne did not pass' only TestOne
TEST_RESULTS='--- PASS: TestOne (0.00s)'
CHILD_STATUS=2 WANT_FILTER='-test.run=^(TestOne)$' run_case 1 'pkg: test binary exited with status 2' only TestOne

# The child signals its own PID and exits even if it inherited SIGINT ignored.
INTERRUPT=1 WANT_FILTER='-test.run=^(TestInterrupt)$' run_case 0 '--- PASS: TestInterrupt ' only TestInterrupt
echo 'test selection, verdicts, and SIGINT passed'
