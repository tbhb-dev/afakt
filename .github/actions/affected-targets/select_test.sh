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

# Stand in for Bazel and target-determinator. Keep the diff and checkouts real.
# Files in the checkout choose what they answer, so each commit has its own
# answers.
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
*--query_file=*) cat "${!##--query_file=}" ;;
*cquery*) echo '{}' ;;
*query*)
  [[ ! -e broken ]] || exit 7
  printf '%s\n' //pkg:test //consumer:test //unrelated:test
  [[ ! -e added.go ]] || echo //added:test
  [[ ! -e many.go ]] || printf '//many/%064d:test\n' {1..2000}
  ;;
*) exit 1 ;;
esac
MOCK
cat >"$TD" <<'MOCK'
#!/usr/bin/env bash
base=${!#}
while (($# > 1)); do
  case $1 in
  -bazel) bazel=$2 ;;
  -targets) targets=$2 ;;
  esac
  shift
done
# The real one's longest query names the targets twice.
query=$("$bazel" cquery "$targets - kind(alias, $targets)")
[[ $query == *//pkg:test*//pkg:test* && $query == *//consumer:test* ]] || exit 1
# The real one fails on a target that the base doesn't have.
[[ $query != *//added:test* ]] || git cat-file -e "$base:added.go" || exit 1
if [[ -e td-fails ]]; then
  git checkout -q --detach "$base"
  exit 1
fi
for label in //pkg:bin //pkg:lib //pkg:fixture; do
  [[ $query != *"$label"* ]] || echo "$label Changes: source"
done
git diff --quiet "$base" HEAD -- source.go && exit 0
grep -o '//many/[0-9]*:test' <<<"$query" | sort | uniq -d | sed 's/$/ Changes: source/'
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
  local head changes
  head=$(git rev-parse HEAD)
  changes=$(git status --porcelain)
  [[ $head == "$HEAD_SHA" && -z $changes ]]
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

# Only the head has the added test, so target-determinator can't compare it.
BASE_SHA=$(git rev-parse HEAD)
touch added.go
check //added:test

# Every candidate reaches Bazel, also when they're too long for an argument.
touch many.go
git add .
git commit -qm 'many tests'
BASE_SHA=$(git rev-parse HEAD)
echo many >>source.go
mapfile -t many < <(printf '//many/%064d:test\n' {1..2000})
check //consumer:test "${many[@]}" //pkg:test
git rm -q many.go

# When a tool fails at either commit, everything runs, on the event's head.
touch broken
git add .
git commit -qm 'broken base'
BASE_SHA=$(git rev-parse HEAD)
git rm -q broken
check //...
grep -Fq 'reason=the query of base candidate tests failed' "$GITHUB_OUTPUT"
BASE_SHA=$(git rev-parse HEAD)
touch td-fails
check //...
grep -Fq 'reason=target-determinator failed' "$GITHUB_OUTPUT"
git rm -q td-fails

# Each path alone must select //..., which the whole build graph reads.
for path in .bazelrc rules/.bazelrc rules/preset.bazelrc MODULE.bazel MODULE.bazel.lock \
  rules/MODULE.bazel cmd/afakt/status.sh; do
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
