#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Asks GitHub which jobs passed already, so that main doesn't repeat them, and
# saves the few macOS runners for the merge queue.
#
# Usage: merge-queue.sh rest
#          Writes which jobs a push to main still has to run to GITHUB_OUTPUT.
#          It leaves out a job that passed on this commit or an earlier one, in
#          the queue or on main, when nothing since then changes it. A job has
#          to pass once in 24 hours, because the choice of jobs can miss a file.
#          os=[...] holds the runners of the binary job, and binary=false,
#          kernel=false and agents=false leave out a whole job. An incomplete
#          answer from GitHub, a failed comparison in Git, and a failed query
#          leave nothing out.
#        merge-queue.sh wait
#          Returns once every merge group's macOS job has a runner, or after
#          half an hour. A failed read doesn't hold anyone up.
#        merge-queue.sh due
#          Writes due=true or due=false to GITHUB_OUTPUT: whether the Mac cache
#          may build, which it does at most once an hour. A failed read says no.
set -euo pipefail

api=repos/${GITHUB_REPOSITORY:?}/actions
mac='afakt (macos-latest)'

# runs QUERY: the IDs of CI's merge group runs that match.
runs() {
  gh api "$api/workflows/ci.yml/runs?event=merge_group&per_page=100&$1" --jq '.workflow_runs[].id'
}

# jobs ID: each job of a run as its status, conclusion and name.
jobs() {
  gh api "$api/runs/$1/jobs?per_page=100" --jq '.jobs[] | "\(.status) \(.conclusion) \(.name)"'
}

# history COMMIT...: what CI's jobs did on these commits. GitHub lists the oldest
# runs of a commit first: the queue's, and then the push's. Its filter for a
# job's name finds nothing, so this one is for GitHub Actions.
history() {
  local commit parts=
  for commit; do parts+=" c$commit: object(oid: \"$commit\") { ...jobs }"; done
  gh api graphql -f query="
    { repository(owner: \"${GITHUB_REPOSITORY%/*}\", name: \"${GITHUB_REPOSITORY#*/}\") {$parts } }
    fragment jobs on Commit { checkSuites(first: 100, filterBy: {appId: 15368}) {
      pageInfo { hasNextPage } nodes {
      workflowRun { event workflow { name } }
      checkRuns(first: 50, filterBy: {checkType: LATEST, status: COMPLETED}) {
        pageInfo { hasNextPage } nodes {
        name conclusion completedAt detailsUrl } } } } }"
}

# last JOB: the commit where this job ran last, and the run, if it passed there
# in the last 24 hours. A job that was left out itself didn't run. An answer that's
# missing or cut off can hide a later failure, so no commit before it counts.
last() {
  jq -enr --arg job "$1" '
    ([inputs.data.repository] | add) as $on
    | first($ARGS.positional[] as $commit | $on["c" + $commit].checkSuites
      | if all(.pageInfo, .nodes[].checkRuns.pageInfo; .hasNextPage == false) then .
        else error("the answer for \($commit) is missing or cut off") end
      | [.nodes[] | select(.workflowRun
          | .workflow.name == "CI" and (.event == "push" or .event == "merge_group"))
        | .checkRuns.nodes[] | select(.name == $job and .conclusion != "SKIPPED")]
      | select(length > 0) | max_by(.completedAt) + {$commit})
    | select(.conclusion == "SUCCESS" and (.completedAt | fromdate) > now - 86400)
    | "\(.commit) \(.detailsUrl)"' "$work/history" --args "${commits[@]}"
}

# unchanged CHECK COMMIT: nothing since this commit can change what the check
# tests. The workflows, this choice, the toolchains and the lock files change all.
unchanged() {
  local changed
  [[ $2 != "$GITHUB_SHA" ]] || return 0
  changed=$(git -c core.quotePath=false diff --no-renames --name-only "$2" "$GITHUB_SHA") || return 1
  ! grep -Eq '^(\.github|ci/run|ci/select)/|(^|/)(go\.(mod|sum)|mise\.toml|\.bazel(rc|version)|[^/]*MODULE\.bazel)$|(\.lock|lock\.(json|yaml))$' \
    <<<"$changed" || return 1
  : >"$work/chosen"
  BASE_SHA=$2 GITHUB_EVENT_NAME=merge_group GITHUB_OUTPUT=$work/chosen \
    bash ci/select/choose-jobs.sh "$1" >"$work/log" || return 1
  grep -Fxq "$1=false" "$work/chosen"
}

# spare CHECK JOB...: main can leave these jobs out, and the log says why.
spare() {
  local check=$1 job at said=
  shift
  for job; do
    at=$(last "$job") || return 1
    unchanged "$check" "${at% *}" || return 1
    said+="main leaves out \"$job\": it passed on ${at% *}, and nothing since then changes it: ${at#* }"$'\n'
  done
  printf '%s' "$said"
}

# A run wants a runner until its macOS job starts, unless its matrix left macOS
# out. A skipped matrix job keeps the unexpanded name.
pending() {
  local status ids id list
  for status in queued in_progress; do
    ids=$(runs "status=$status") || return 1
    for id in $ids; do
      list=$(jobs "$id") || return 1
      # shellcheck disable=SC2016 # The name is GitHub's, not a variable.
      grep -Eq '^(in_progress|completed) [a-z_]+ afakt \((macos-latest|\$\{\{ matrix\.os \}\})\)$' <<<"$list" ||
        { grep -Fq ' afakt (ubuntu' <<<"$list" && ! grep -Fq " $mac" <<<"$list"; } || return 0
    done
  done
  return 1
}

# The newest run that built holds the last build's start, because Mac cache runs
# one at a time.
due() {
  local ids id started at now
  ids=$(gh api "$api/workflows/mac-cache.yml/runs?per_page=100" --jq '.workflow_runs[].id') || return 1
  for id in $ids; do
    started=$(gh api "$api/runs/$id/jobs?per_page=100" \
      --jq '.jobs[] | select(.name == "Build for Macs" and .conclusion != "skipped") | .started_at') || return 1
    [[ -n $started ]] || continue
    [[ $started == ????-??-??T* ]] && at=$(date -d "$started" +%s) || return 1
    now=$(date +%s) || return 1
    ((now - at >= 3600))
    return
  done
}

case ${1:-} in
rest)
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  # The branches that main merged don't count, because CI tested them together
  # with an older main. GitHub refuses to read many of them at once. When one
  # read fails, the newer commits still count.
  commits=$(git log --first-parent -n 100 --format=%H "$GITHUB_SHA")
  mapfile -t commits <<<"$commits"
  : >"$work/history"
  for ((i = 0; i < ${#commits[@]}; i += 10)); do
    history "${commits[@]:i:10}" >"$work/answer" || break
    cat "$work/answer" >>"$work/history"
  done
  os=
  for runner in ubuntu-26.04 macos-latest windows-latest; do
    spare binary "afakt ($runner)" || os+=",\"$runner\""
  done
  {
    echo "os=[${os#,}]"
    [[ -n $os ]] || echo binary=false
  } | tee -a "${GITHUB_OUTPUT:?}"
  ! spare kernel 'Boot the kernel on both hypervisors' || echo kernel=false | tee -a "$GITHUB_OUTPUT"
  ! spare agents "Test the agents' image (ubuntu-26.04)" "Test the agents' image (ubuntu-26.04-arm)" ||
    echo agents=false | tee -a "$GITHUB_OUTPUT"
  ;;
wait)
  deadline=$((SECONDS + ${WAIT_SECONDS:-1800}))
  while pending; do
    if ((SECONDS >= deadline)); then
      echo 'merge-queue: the queue stayed busy; going on'
      break
    fi
    sleep "${POLL_SECONDS:-60}"
  done
  ;;
due)
  answer=false
  ! due || answer=true
  echo "due=$answer" | tee -a "${GITHUB_OUTPUT:?}"
  ;;
*)
  echo 'usage: merge-queue.sh rest|wait|due' >&2
  exit 2
  ;;
esac
