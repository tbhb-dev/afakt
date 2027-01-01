#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks fuzz.sh in a repository of its own, with a stand-in for Bazel.
set -euo pipefail

script=$PWD/$1
workflow=$PWD/$2
cd "$TEST_TMPDIR"
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1 BAZEL=$PWD/bazel CALLS=$PWD/calls
cat >bazel <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$CALLS"
[[ $* != *'^FuzzBad$'* ]] || {
  mkdir -p a/testdata/fuzz/FuzzBad
  echo found >a/testdata/fuzz/FuzzBad/0a1b
  exit 1
}
STUB
chmod +x bazel

git init -q repo
cd repo
mkdir -p ci/run a/testdata/fuzz/FuzzBad b vendor
cp "$script" ci/run/fuzz.sh
touch a/testdata/fuzz/FuzzBad/seed
echo 'func FuzzBad(f *testing.F) {' >a/a_test.go
echo 'func FuzzGood(f *testing.F) {' >b/b_test.go
echo 'func FuzzVendor(f *testing.F) {' >vendor/c_test.go
echo 'func FuzzMac(f *testing.F) {' >b/d_darwin_test.go
echo 'func FuzzWindows(f *testing.F) {' >b/e_windows_test.go
git add .

fail() {
  echo "$1" >&2
  exit 1
}

! bash ci/run/fuzz.sh ../out >../log 2>&1 || fail 'a target that fails has to fail the run'
grep -Fq -- '-fuzz ^FuzzGood$ -fuzztime 1m ./b' "$CALLS" || fail 'the next target has to run after a failure'
! grep -q FuzzVendor "$CALLS" || fail 'a vendored target ran'
! grep -qE 'FuzzMac|FuzzWindows' "$CALLS" || fail 'a target for another system ran'
grep -Fqx found ../out/a/testdata/fuzz/FuzzBad/0a1b || fail 'the input that failed is missing'
[[ ! -e ../out/a/testdata/fuzz/FuzzBad/seed ]] || fail 'a seed counts as an input that failed'
grep -Fq "bazelisk test --test_filter='^FuzzBad\$' //a:all" ../out/repeat.txt || fail 'the command is missing'
[[ -e ../out/a-FuzzBad.log && ! -e ../out/b-FuzzGood.log ]] || fail 'only a failure keeps its log'

bash ci/run/fuzz.sh ../good b/b_test.go >../log 2>&1 || fail 'a target that passes has to pass'
rmdir ../good || fail 'a run that passes leaves nothing'
bash ci/run/fuzz.sh ../mac b/d_darwin_test.go >../log 2>&1 || fail 'a named target for macOS has to pass'
grep -Fq -- '-fuzz ^FuzzMac$' "$CALLS" || fail 'a named target for macOS has to run'
! bash ci/run/fuzz.sh ../none docs >../log 2>&1 || fail 'a run without a target has to fail'

# The parts together run what the serial run does, each target once. Targets in
# one file and targets with one name in two packages count apart. Six parts are
# more than there are targets.
echo 'func FuzzGood(f *testing.F) {' >a/f_test.go
echo 'func FuzzMore(f *testing.F) {' >>a/f_test.go
git add a/f_test.go
ran() { grep -o -- '-fuzz .*' "$CALLS" | sort; }
: >"$CALLS"
! bash ci/run/fuzz.sh ../serial >../log 2>&1 || fail 'the serial run has to fail'
serial=$(ran)
found=$(wc -l <<<"$serial")
((found == 4)) || fail 'the serial list has four targets'
for count in 1 2 3 4 6; do
  : >"$CALLS"
  for ((index = 0; index < count; index++)); do
    FUZZ_PART=$index/$count bash ci/run/fuzz.sh ../union >../log 2>&1 || true
  done
  union=$(ran)
  diff <(echo "$serial") <(echo "$union") || fail "$count parts don't run each target once"
done

# The part with the target that fails goes on to its next one and keeps the
# evidence. The other part passes.
rm a/testdata/fuzz/FuzzBad/0a1b
: >"$CALLS"
! FUZZ_PART=0/2 bash ci/run/fuzz.sh ../first >../log 2>&1 || fail 'the part with the failure has to fail'
first=$(ran | cut -d' ' -f2,5)
[[ $first == $'^FuzzBad$ ./a\n^FuzzMore$ ./a' ]] ||
  fail 'the part ran other targets than its own'
grep -Fqx found ../first/a/testdata/fuzz/FuzzBad/0a1b || fail 'the part lost the input'
[[ -e ../first/a-FuzzBad.log ]] || fail 'the part lost its log'
grep -Fq FuzzBad ../first/repeat.txt || fail 'the part lost the command'
: >"$CALLS"
FUZZ_PART=1/2 bash ci/run/fuzz.sh ../second >../log 2>&1 || fail 'the other part has to pass'
second=$(ran | wc -l)
((second == 2)) || fail 'the other part has to run its targets'
rmdir ../second || fail 'a part that passes leaves nothing'
for part in 2/2 1 /2 a/b; do
  ! FUZZ_PART=$part bash ci/run/fuzz.sh ../wrong >../log 2>&1 || fail "FUZZ_PART=$part has to fail"
done

# Without these lines each job would fuzz everything, or stop the others.
grep -Fq "FUZZ_PART: \${{ strategy.job-index }}/\${{ strategy.job-total }}" "$workflow" ||
  fail 'the workflow has to give each job its part'
grep -Eq '^ +fail-fast: false$' "$workflow" || fail 'a job that fails would stop the others'
grep -Fq "name: fuzz-failures-\${{ matrix.part }}" "$workflow" || fail 'each job needs its own artifact'
