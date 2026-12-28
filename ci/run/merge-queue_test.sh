#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks merge-queue.sh against a stand-in for GitHub.
set -euo pipefail
script=$PWD/ci/run/merge-queue.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/queue.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export PATH="$scratch:$PATH" GITHUB_OUTPUT=$scratch/output GITHUB_REPOSITORY=o/r GITHUB_SHA=abc
export WAIT_SECONDS=0 POLL_SECONDS=0

# One run, with the jobs that JOB names, one on each line.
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
# rest WANT...: the lines that a push writes to GITHUB_OUTPUT.
rest() {
  : >"$GITHUB_OUTPUT"
  bash "$script" rest >"$scratch/log"
  diff -u <(printf '%s\n' "$@") "$GITHUB_OUTPUT"
}
# A skipped matrix job keeps the unexpanded name.
# shellcheck disable=SC2016 # GitHub's expression, not a variable.
skipped='completed skipped afakt (${{ matrix.os }})'
export JOB='completed success afakt (macos-latest)'
rest 'os=["ubuntu-26.04","windows-latest"]'
grep -Fxq 'main leaves out "afakt (macos-latest)": the merge queue passed it on this commit' "$scratch/log"
FAIL_GH=1 rest "$all"
JOB='completed failure afakt (macos-latest)' rest "$all"
JOB=$skipped rest "$all"
JOB='completed skipped afakt (macos-latest)' rest "$all"
JOB='in_progress null afakt (macos-latest)' rest "$all"
binaries=$'completed success afakt (ubuntu-26.04)\ncompleted success afakt (windows-latest)'
JOB=$binaries rest 'os=["macos-latest"]'
FAIL_JOBS=1 JOB=$binaries rest "$all"
JOB=$binaries$'\n'$JOB rest 'os=[]' binary=false
JOB='completed success Boot the kernel on both hypervisors' rest "$all" kernel=false
JOB='completed failure Boot the kernel on both hypervisors' rest "$all"
# The agents' image counts only when both systems passed.
agents="completed success Test the agents' image (ubuntu-26.04)"
JOB=$agents rest "$all"
JOB="$agents"$'\n'"${agents/26.04/26.04-arm}" rest "$all" agents=false
# The names are those of the jobs in ci.yml.
# shellcheck disable=SC2016 # GitHub's expressions, not variables.
for name in 'afakt (${{ matrix.os }})' 'Boot the kernel on both hypervisors' "Test the agents' image (\${{ matrix.runner }})"; do
  grep -Fxq "    name: $name" .github/workflows/ci.yml || { echo "ci.yml has no job $name" >&2 && exit 1; }
done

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
