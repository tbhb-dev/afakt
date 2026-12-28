#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Asks GitHub what the merge queue did, so that main doesn't repeat it, and saves
# the few macOS runners for the queue.
#
# Usage: merge-queue.sh rest
#          Writes which jobs a push to main still has to run to GITHUB_OUTPUT.
#          It leaves out those that the merge queue passed on this commit:
#          os=[...] holds the runners of the binary job, and binary=false,
#          kernel=false and agents=false leave out a whole job. A failed read
#          leaves nothing out.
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

# queue: the names of the jobs that the merge queue passed on this commit.
queue() {
  local ids id list
  ids=$(runs "head_sha=${GITHUB_SHA:?}") || return 1
  for id in $ids; do
    list=$(jobs "$id") || return 1
    sed -n 's/^completed success //p' <<<"$list"
  done
}

# passed JOB...: the merge queue passed all these jobs, and the log says so.
passed() {
  local job
  for job; do
    grep -Fxq "$job" <<<"$names" || return 1
  done
  printf 'main leaves out "%s": the merge queue passed it on this commit\n' "$@"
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
  names=$(queue) || names=
  os=
  for runner in ubuntu-26.04 macos-latest windows-latest; do
    passed "afakt ($runner)" || os+=",\"$runner\""
  done
  {
    echo "os=[${os#,}]"
    [[ -n $os ]] || echo binary=false
  } | tee -a "${GITHUB_OUTPUT:?}"
  ! passed 'Boot the kernel on both hypervisors' || echo kernel=false | tee -a "$GITHUB_OUTPUT"
  ! passed "Test the agents' image (ubuntu-26.04)" "Test the agents' image (ubuntu-26.04-arm)" ||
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
