#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
script=$PWD/.github/actions/affected-targets/select.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/select.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP=$scratch GITHUB_OUTPUT=$scratch/output EVENT=pull_request
export GITHUB_STEP_SUMMARY=$scratch/summary
export PATH="$scratch:$PATH" TD=$scratch/td

# Stand in for Bazel and target-determinator. Keep the diff and worktrees real.
cat >"$scratch/bazel" <<'MOCK'
#!/usr/bin/env bash
case "$*" in
*'kind(rule,'*)
  echo '{"rule":{"name":"//pkg:lib","ruleClass":"go_library"}}'
  echo '{"rule":{"name":"//pkg:bin","ruleClass":"go_binary","ruleInput":["//pkg:lib"]}}'
  echo '{"rule":{"name":"//pkg:fixture","ruleClass":"go_library"}}'
  echo '{"rule":{"name":"//pkg:test","ruleClass":"go_test","ruleInput":["//pkg:fixture"]}}'
  ;;
*streamed_jsonproto*) ;;
*cquery*) echo '{}' ;;
*query*) printf '%s\n' //pkg:test //consumer:test //unrelated:test ;;
*) exit 1 ;;
esac
MOCK
cat >"$TD" <<'MOCK'
#!/usr/bin/env bash
[[ $* == *//pkg:test* && $* == *//consumer:test* ]] || exit 1
for label in //pkg:bin //pkg:lib //pkg:fixture; do
  [[ $* != *"$label"* ]] || echo "$label Changes: source"
done
# The last argument is the base passed to target-determinator.
git diff --quiet "${!#}" HEAD -- source.go && exit 0
printf '%s\n' '//pkg:test Changes: source' '//consumer:test Changes: dependency'
MOCK
chmod +x "$TD" "$scratch/bazel"

git init -q "$scratch/repo"
cd "$scratch/repo"
git config user.name Test
git config user.email test@example.org
touch MODULE.bazel
git add .
git commit -qm base
export BASE_SHA HEAD_SHA
BASE_SHA=$(git rev-parse HEAD)

check() {
  git add .
  git commit -qm change
  HEAD_SHA=$(git rev-parse HEAD)
  : >"$GITHUB_OUTPUT"
  bash "$script"
  local targets
  targets=$(sed -n 's/^file=//p' "$GITHUB_OUTPUT")
  diff -u <(if (($#)); then printf '%s\n' "$@"; fi) "$targets"
}

touch README.md
EVENT=merge_group check
touch notes.md
EVENT=push check //...

BASE_SHA=$(git rev-parse HEAD)
touch source.go
check //consumer:test //pkg:test
# The build also takes the targets that no other target names.
echo binary >>source.go
BUILD_TARGETS=true check //consumer:test //pkg:bin //pkg:test
# A second queued change touches only docs. The first still affects tests.
echo docs >>README.md
EVENT=merge_group check //consumer:test //pkg:test
echo '# changed' >>MODULE.bazel
check //...

# Each path alone must select //..., which the whole build graph reads.
for path in .bazelrc rules/.bazelrc rules/preset.bazelrc MODULE.bazel MODULE.bazel.lock \
  rules/MODULE.bazel; do
  BASE_SHA=$(git rev-parse HEAD)
  if [[ $path == */* ]]; then mkdir -p "${path%/*}"; fi
  echo '# changed' >>"$path"
  EVENT=merge_group check //...
  grep -Fxq 'all=true' "$GITHUB_OUTPUT"
done

# The merge queue selects for these like a pull request does.
BASE_SHA=$(git rev-parse HEAD)
mkdir -p .github/workflows
echo '# changed' >>.github/workflows/ci.yml
echo '# changed' >>BUILD.bazel
EVENT=merge_group check
grep -Fxq 'all=false' "$GITHUB_OUTPUT"

# Main advanced after the PR branched off. Only the PR's changes belong in
# the tested merge's diff and commit range, even when the event base is stale.
stale_base=$(git rev-parse HEAD)
git switch -qc pr
echo docs >>README.md
git commit -qam 'PR docs'
pr_head=$(git rev-parse HEAD)
git switch -qc advanced-main "$stale_base"
echo main >>source.go
git commit -qam 'Main source change'
main_head=$(git rev-parse HEAD)
git merge --quiet --no-ff --no-edit pr
HEAD_SHA=$(git rev-parse HEAD)
BASE_SHA="$HEAD_SHA^1"
commits=$(git rev-list --no-merges "$BASE_SHA..$HEAD_SHA")
files=$(git diff --name-only "$BASE_SHA" "$HEAD_SHA")
[[ $commits == "$pr_head" ]]
[[ $files == README.md ]]
: >"$GITHUB_OUTPUT"
bash "$script"
grep -Fxq 'count=0' "$GITHUB_OUTPUT"
grep -Fxq "reason=target-determinator compared $main_head with $HEAD_SHA" "$GITHUB_OUTPUT"
