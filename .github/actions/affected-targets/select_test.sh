#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
script=$PWD/.github/actions/affected-targets/select.sh
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP=$scratch GITHUB_OUTPUT=$scratch/output EVENT=pull_request
export GITHUB_STEP_SUMMARY=$scratch/summary
export PATH="$scratch:$PATH" TD=$scratch/td

# Stand in for Bazel and target-determinator. Keep the diff and worktrees real.
cat >"$scratch/bazel" <<'MOCK'
#!/usr/bin/env bash
case "$*" in
*streamed_jsonproto*) ;;
*cquery*) echo '{}' ;;
*query*) printf '%s\n' //pkg:test //consumer:test //unrelated:test ;;
*) exit 1 ;;
esac
MOCK
cat >"$TD" <<'MOCK'
#!/usr/bin/env bash
[[ $* == *//pkg:test* && $* == *//consumer:test* ]] || exit 1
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
# A second queued change touches only docs. The first still affects tests.
echo docs >>README.md
EVENT=merge_group check //consumer:test //pkg:test
echo '# changed' >>MODULE.bazel
check //...

# Each path alone must select //..., which also enables the binary matrix.
for path in .github/workflows/ci.yml .github/workflows/other.yml \
  .github/actions/affected-targets/{select.sh,action.yml} .github/actions/other/action.yml \
  .bazelrc rules/.bazelrc rules/preset.bazelrc MODULE.bazel MODULE.bazel.lock rules/MODULE.bazel \
  BUILD BUILD.bazel pkg/BUILD pkg/BUILD.bazel; do
  BASE_SHA=$(git rev-parse HEAD)
  if [[ $path == */* ]]; then mkdir -p "${path%/*}"; fi
  echo '# changed' >>"$path"
  EVENT=merge_group check //...
  grep -Fxq 'all=true' "$GITHUB_OUTPUT"
done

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
