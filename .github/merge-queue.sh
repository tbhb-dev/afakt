#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Saves GitHub's few macOS runners for the merge queue.
#
# Usage: merge-queue.sh matrix
#          Writes os=[...], the runners of CI's binary job, to GITHUB_OUTPUT. A
#          push leaves macOS out when the merge queue passed its job on this
#          commit.
#        merge-queue.sh wait
#          Returns once every merge group's macOS job is over, or after
#          WAIT_SECONDS, half an hour by default. A failed read doesn't hold
#          anyone up.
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

passed() {
  local ids id list
  ids=$(runs "head_sha=${GITHUB_SHA:?}") || return 1
  for id in $ids; do
    list=$(jobs "$id") || return 1
    ! grep -Fxq "completed success $mac" <<<"$list" || return 0
  done
  return 1
}

# A run wants a runner until its macOS job is over, unless its matrix left macOS
# out. A skipped matrix job keeps the unexpanded name.
pending() {
  local status ids id list
  for status in queued in_progress; do
    ids=$(runs "status=$status") || return 1
    for id in $ids; do
      list=$(jobs "$id") || return 1
      # shellcheck disable=SC2016 # The name is GitHub's, not a variable.
      grep -Eq '^completed [a-z_]+ afakt \((macos-latest|\$\{\{ matrix\.os \}\})\)$' <<<"$list" ||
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
matrix)
  os='"ubuntu-26.04","macos-latest","windows-latest"'
  if [[ ${GITHUB_EVENT_NAME:?} == push ]] && passed; then
    os='"ubuntu-26.04","windows-latest"'
  fi
  echo "os=[$os]" | tee -a "${GITHUB_OUTPUT:?}"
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
  echo 'usage: merge-queue.sh matrix|wait|due' >&2
  exit 2
  ;;
esac
