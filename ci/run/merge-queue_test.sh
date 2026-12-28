#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks merge-queue.sh against a stand-in for GitHub.
set -euo pipefail
script=$PWD/ci/run/merge-queue.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/queue.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export PATH="$scratch:$PATH" GITHUB_OUTPUT=$scratch/output GITHUB_REPOSITORY=o/r GITHUB_SHA
export WAIT_SECONDS=0 POLL_SECONDS=0

# One run, with the jobs that JOB names, one on each line.
cat >"$scratch/gh" <<'MOCK'
#!/usr/bin/env bash
[[ -z ${FAIL_GH:-} ]] || exit 1
case $2 in
graphql) cat "$HISTORY" ;;
*/jobs\?*)
  [[ -z ${FAIL_JOBS:-} ]] || exit 1
  echo "$JOB"
  ;;
*mac-cache.yml/runs*) echo 1 ;;
*status=in_progress*) echo 1 ;;
esac
MOCK
chmod +x "$scratch/gh"

# A repository whose choice of jobs is a stand-in. It says that the checks in
# CHANGED need to run, and writes down what it was asked.
export ASKED=$scratch/asked HISTORY=$scratch/history.json HOME=$scratch
repo=$scratch/repo
mkdir -p "$repo/ci/select"
cat >"$repo/ci/select/choose-jobs.sh" <<'MOCK'
echo "$1 $BASE_SHA $GITHUB_EVENT_NAME" >>"$ASKED"
[[ -z ${FAIL_CHOICE:-} ]] || exit 1
value=false
[[ " ${CHANGED:-} " != *" $1 "* ]] || value=true
echo "$1=$value" >>"$GITHUB_OUTPUT"
MOCK
git -C "$repo" init -q -b main
git -C "$repo" config user.name test
git -C "$repo" config user.email test@localhost
# push FILE: commits a change to it, as a push to main does.
push() {
  mkdir -p "$(dirname "$repo/$1")"
  echo "$1" >>"$repo/$1"
  git -C "$repo" add -A
  git -C "$repo" commit -q -m "$1"
  before=${GITHUB_SHA:-}
  GITHUB_SHA=$(git -C "$repo" rev-parse HEAD)
}

ago() { date -u -d "$1 minutes ago" +%Y-%m-%dT%H:%M:%SZ; }
# ran COMMIT JOB [CONCLUSION] [END]: adds a job of WORKFLOW to GitHub's answer, from a
# run that EVENT started. END is in minutes before now, or anything else.
ran() {
  local end=${4-1439}
  [[ ! $end =~ ^[0-9]+$ ]] || end=$(ago "$end")
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "${3-SUCCESS}" "$end" "${WORKFLOW:-CI}" "${EVENT:-push}" >>"$scratch/ran"
}
nothing() { : >"$scratch/ran"; }
# rest WANT...: the lines that a push writes to GITHUB_OUTPUT.
rest() {
  : >"$GITHUB_OUTPUT"
  : >"$ASKED"
  # The answer has every commit, and those of the branch too. MISSING has none, and
  # the lists of CUT go on: its suites, or with CUT_RUNS=true the jobs of one.
  git -C "$repo" log --format=%H | jq -Rn --rawfile ran "$scratch/ran" \
    --arg missing "${MISSING:-}" --arg cut "${CUT:-}" --argjson runs "${CUT_RUNS:-false}" '
    [$ran | splits("\n") | select(. != "") / "\t"] as $ran
    | [inputs | . as $commit | {key: "c\($commit)", value: (if . == $missing then null else {checkSuites: {pageInfo: {hasNextPage: (. == $cut and ($runs | not))}, nodes: [$ran[] | select(.[0] == $commit)
      | {workflowRun: {event: .[5], workflow: {name: .[4]}}, checkRuns: {pageInfo: {hasNextPage: ($commit == $cut and $runs)}, nodes: [{name: .[1], conclusion: .[2], completedAt: .[3], detailsUrl: "https://run/\($commit)"}]}}]}} end)}]
    | {data: {repository: from_entries}}' >"$HISTORY"
  (cd "$repo" && bash "$script" rest) >"$scratch/log"
  diff -u <(printf '%s\n' "$@") "$GITHUB_OUTPUT"
}
linux='afakt (ubuntu-26.04)' mac='afakt (macos-latest)' windows='afakt (windows-latest)'
kernel='Boot the kernel on both hypervisors'
agents="Test the agents' image (ubuntu-26.04)" agents_arm="Test the agents' image (ubuntu-26.04-arm)"
all='os=["ubuntu-26.04","macos-latest","windows-latest"]'

push first.md
push page.md
push code.go
nothing
rest "$all"

# What passed on this commit stays out, and nothing needs a comparison.
ran "$GITHUB_SHA" "$mac"
rest 'os=["ubuntu-26.04","windows-latest"]'
[[ ! -s $ASKED ]]
FAIL_GH=1 rest "$all"
ran "$GITHUB_SHA" "$linux"
ran "$GITHUB_SHA" "$windows"
rest 'os=[]' binary=false

# What passed on an earlier commit stays out unless something changes it. The log
# names the commit and the run. macOS takes the wide check, and not `mac`.
nothing
ran "$before" "$mac"
ran "$before" "$kernel"
rest 'os=["ubuntu-26.04","windows-latest"]' kernel=false
grep -Fxq "main leaves out \"$mac\": it passed on $before, and nothing since then changes it: https://run/$before" "$scratch/log"
diff -u <(printf '%s\n' "binary $before merge_group" "kernel $before merge_group") "$ASKED"
CHANGED=binary rest "$all" kernel=false
CHANGED=kernel rest 'os=["ubuntu-26.04","windows-latest"]'
FAIL_CHOICE=1 rest "$all"

# An answer that's missing or cut off can hide a later failure, but only in the
# commits since the pass.
nothing
ran "$before" "$kernel"
ran "$GITHUB_SHA" "$mac" SKIPPED
MISSING=$GITHUB_SHA rest "$all"
CUT=$GITHUB_SHA rest "$all"
CUT=$GITHUB_SHA CUT_RUNS=true rest "$all"
CUT=$before rest "$all"
older=$(git -C "$repo" rev-parse HEAD~2)
CUT=$older rest "$all" kernel=false

# Another workflow's job can have the same name.
nothing
WORKFLOW=Other ran "$before" "$kernel"
rest "$all"
# A pull request's run belongs to its head commit, but tests a merge with it.
EVENT=pull_request ran "$before" "$kernel"
rest "$all"
EVENT=merge_group ran "$before" "$kernel"
rest "$all" kernel=false

# The agents' image counts only when both systems passed.
nothing
ran "$before" "$agents"
rest "$all"
ran "$GITHUB_SHA" "$agents_arm"
rest "$all" agents=false

# Only a pass counts, for 24 hours after its end. A job that was left out itself
# doesn't count at all, and doesn't renew the one before it.
nothing
ran "$before" "$kernel"
ran "$GITHUB_SHA" "$kernel" SKIPPED 1
rest "$all" kernel=false
for conclusion in FAILURE CANCELLED TIMED_OUT ''; do
  nothing
  ran "$before" "$kernel"
  ran "$GITHUB_SHA" "$kernel" "$conclusion"
  rest "$all"
done
for end in 1441 soon ''; do
  nothing
  ran "$before" "$kernel" SUCCESS "$end"
  ran "$GITHUB_SHA" "$kernel" SKIPPED 1
  rest "$all"
done
# On one commit, the last run counts.
nothing
ran "$before" "$kernel" SUCCESS 10
ran "$before" "$kernel" FAILURE 20
rest "$all" kernel=false
ran "$before" "$kernel" FAILURE 5
rest "$all"
# A pass on a branch that main merged doesn't count.
git -C "$repo" checkout -q -b branch
push branch.go
branch=$GITHUB_SHA
git -C "$repo" checkout -q main
push main.go
git -C "$repo" merge -q --no-ff -m merge branch
GITHUB_SHA=$(git -C "$repo" rev-parse HEAD)
before=$(git -C "$repo" rev-parse HEAD^)
nothing
ran "$branch" "$kernel"
rest "$all"
ran "$before" "$kernel"
rest "$all" kernel=false

# These change every job, whatever the choice says.
for file in .github/workflows/other.yml .github/actions/a/action.yml ci/select/b.sh ci/run/c.sh go.sum rules/uv.lock \
  design/pnpm-lock.yaml images/apk.lock.json rules/MODULE.bazel images/base.MODULE.bazel MODULE.bazel.lock .bazelrc \
  rules/.bazelversion mise.toml; do
  push "$file"
  nothing
  ran "$before" "$kernel"
  rest "$all"
done
# So does one that moves away, or whose name Git would quote.
git -C "$repo" mv ci/run/c.sh c.sh
push page.md
nothing
ran "$before" "$kernel"
rest "$all"
push ci/run/ö.sh
nothing
ran "$before" "$kernel"
rest "$all"
for file in internal/clock.go locks.md; do
  push "$file"
  nothing
  ran "$before" "$kernel"
  rest "$all" kernel=false
done

# The names are those in ci.yml.
grep -Fxq 'name: CI' .github/workflows/ci.yml
for name in "afakt (\${{ matrix.os }})" 'Boot the kernel on both hypervisors' "Test the agents' image (\${{ matrix.runner }})"; do
  grep -Fxq "    name: $name" .github/workflows/ci.yml || { echo "ci.yml has no job $name" >&2 && exit 1; }
done

# A skipped matrix job keeps the unexpanded name.
skipped="completed skipped afakt (\${{ matrix.os }})"
export JOB='completed success afakt (macos-latest)'
# busy WANT: whether the wait ran out of time.
busy() {
  local got=no said
  said=$(bash "$script" wait)
  [[ $said != *'stayed busy'* ]] || got=yes
  [[ $got == "$1" ]] || { echo "JOB=$JOB: busy=$got, want $1" >&2 && exit 1; }
}
busy no
JOB=$skipped busy no
JOB='in_progress null afakt (macos-latest)' busy no
JOB='queued null afakt (macos-latest)' busy yes
JOB=$'queued null afakt (ubuntu-26.04)\nqueued null afakt (macos-latest)' busy yes
# A matrix without macOS wants no runner.
JOB=$'queued null afakt (ubuntu-26.04)\nqueued null afakt (windows-latest)' busy no
JOB='in_progress null Choose jobs' busy yes
FAIL_GH=1 busy no
# due WANT: whether the Mac cache may build, after a build that started at JOB.
due() {
  local got
  got=$(bash "$script" due)
  [[ $got == "due=$1" ]] || { echo "JOB=$JOB: $got, want due=$1" >&2 && exit 1; }
}
old=$(ago 61)
recent=$(ago 59)
JOB=$old due true
JOB=$recent due false
# No run has built.
JOB='' due true
JOB=null due false
JOB=soon due false
JOB=$old FAIL_GH=1 due false
JOB=$old FAIL_JOBS=1 due false
echo 'merge-queue: every answer matched'
