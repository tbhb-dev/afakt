#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Prints how long each job of the last ten successful releases took, to choose
# the jobs' time limits. Makes 11 GitHub calls and never repeats one.
set -euo pipefail

api=repos/tbhb-dev/afakt/actions
runs=$(gh api "$api/workflows/release.yml/runs?status=success&per_page=10" \
  --jq '.workflow_runs[] | "\(.id) \(.run_attempt) \(.created_at) \(.run_started_at) \(.updated_at)"')
echo "$runs"
while read -r id _; do
  gh api "$api/runs/$id/jobs?per_page=100" --jq '.jobs[] | [.run_id, .name, .conclusion, .started_at,
    .completed_at, (.completed_at | fromdate) - (.started_at | fromdate)] | @tsv'
done <<<"$runs"
