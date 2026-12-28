#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks fuzz.sh in a repository of its own, with a stand-in for Bazel.
set -euo pipefail

script=$PWD/$1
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
