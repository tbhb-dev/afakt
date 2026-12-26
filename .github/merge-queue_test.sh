#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks merge-queue.sh against a stand-in for GitHub.
set -euo pipefail
script=$PWD/.github/merge-queue.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/queue.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export PATH="$scratch:$PATH" GITHUB_OUTPUT=$scratch/output GITHUB_REPOSITORY=o/r GITHUB_SHA=abc
export WAIT_SECONDS=0 POLL_SECONDS=0

# One run, with the one job that JOB names.
cat >"$scratch/gh" <<'MOCK'
#!/usr/bin/env bash
[[ -z ${FAIL_GH:-} ]] || exit 1
case $2 in
*/jobs\?*)
  [[ -z ${FAIL_JOBS:-} ]] || exit 1
  echo "$JOB"
  ;;
*mac-cache.yml/runs*) echo 1 ;;
*head_sha=abc* | *status=in_progress*) echo 1 ;;
esac
MOCK
chmod +x "$scratch/gh"

all='os=["ubuntu-26.04","macos-latest","windows-latest"]'
rest='os=["ubuntu-26.04","windows-latest"]'
# matrix EVENT WANT
matrix() {
  local got
  got=$(GITHUB_EVENT_NAME=$1 bash "$script" matrix)
  diff -u <(echo "$2") <(echo "$got")
}
# A skipped matrix job keeps the unexpanded name.
# shellcheck disable=SC2016 # GitHub's expression, not a variable.
skipped='completed skipped afakt (${{ matrix.os }})'
export JOB='completed success afakt (macos-latest)'
matrix push "$rest"
matrix merge_group "$all"
FAIL_GH=1 matrix push "$all"
JOB='completed failure afakt (macos-latest)' matrix push "$all"
JOB=$skipped matrix push "$all"
JOB='completed skipped afakt (macos-latest)' matrix push "$all"
JOB=$'completed success afakt (ubuntu-26.04)\ncompleted success afakt (windows-latest)' matrix push "$all"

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
ago() { date -u -d "$1 minutes ago" +%Y-%m-%dT%H:%M:%SZ; }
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
