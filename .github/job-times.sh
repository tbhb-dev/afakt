#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Prints the seconds of each job and step of one workflow run, and each cache
# entry's size. It reads GitHub twice, or three times without a run id.
#
# Usage: job-times.sh <workflow file> <push|pull_request|merge_group> [run id]
#        job-times.sh log <job id>    prints that job's log with one read
set -euo pipefail

repo=repos/tbhb-dev/afakt
[[ $1 != log ]] || exec gh api --allow-escape-sequences "$repo/actions/jobs/$2/logs"
run=${3:-$(gh api "$repo/actions/workflows/$1/runs?event=$2&status=success&per_page=1" \
  --jq '.workflow_runs[0].id')}
echo "run $run of $1 ($2)"
gh api "$repo/actions/runs/$run/jobs?per_page=50" --jq '
  def seconds: if .completed_at and .started_at
    then (.completed_at | fromdate) - (.started_at | fromdate) else 0 end;
  .jobs[] | "\(seconds)\tjob\t\(.id)\t\(.name)",
    (.steps[]? | select(seconds >= 5) | "\(seconds)\tstep\t\t\(.name)")'
gh api "$repo/actions/caches?per_page=100" --jq \
  '.actions_caches[] | "\(.size_in_bytes)\t\(.ref)\t\(.key)"'
