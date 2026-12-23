#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# jq and GraphQL variables are literal program text; data uses --arg or -f.
# shellcheck disable=SC2016
set -euo pipefail

repo=tbhb-dev/afakt
policy=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
rule() { jq -L "$policy" "$@"; }
api() {
  local endpoint=$1; shift
  timeout 120 gh api "repos/$repo/$endpoint" "$@"
}
graphql() { timeout 120 gh api graphql "$@"; }
git_run() { timeout 120 git "$@"; }

# Only the review request receives the App token.
hold() {
  local body comments existing id
  body="<!-- renovate-approval --> Automatic Renovate approval held for human review: $2."
  comments=$(api "issues/$1/comments?per_page=100" --paginate --slurp)
  existing=$(jq -c 'flatten | map(select(.user.login == "github-actions[bot]" and (.body | startswith("<!-- renovate-approval -->")))) | first // empty' <<<"$comments")
  if [[ -z $existing ]]; then
    api "issues/$1/comments" -f "body=$body" >/dev/null
  elif jq -e --arg body "$body" '.body != $body' <<<"$existing" >/dev/null; then
    id=$(jq -er '.id | select(type == "number")' <<<"$existing")
    api "issues/comments/$id" --method PATCH -f "body=$body" >/dev/null
  fi
}

diff_allowed() {
  local directory=$1 base=$2 head=$3 metadata path old new status workflow
  local -a git=(git_run -C "$directory" --literal-pathspecs)
  local -a diff=("${git[@]}" diff --no-renames --no-ext-diff --no-textconv --no-color "$base...$head")
  "${git[@]}" fetch --quiet --no-tags --filter=blob:none origin "$base" "$head" || return 1
  "${diff[@]}" --raw -z -- >"$directory/paths" || return 1
  [[ -s $directory/paths ]] || return 1
  while IFS= read -r -d '' metadata && IFS= read -r -d '' path; do
    read -r old new _ _ status <<<"${metadata:1}"
    [[ $old == 000000 || $old == 100644 ]] && [[ $new == 000000 || $new == 100644 ]] || return 1
    [[ $path == vendor/* ]] && continue
    [[ $status == M && $path != .github/workflows/renovate-approval.yml ]] || return 1
    workflow=false
    case $path in
    go.mod | */go.mod | go.sum | */go.sum | package.json | */package.json | pnpm-lock.yaml | */pnpm-lock.yaml | uv.lock | */uv.lock | pyproject.toml | */pyproject.toml | MODULE.bazel.lock | */MODULE.bazel.lock | mise.lock | */mise.lock) continue ;;
    .github/workflows/*.yml | .github/workflows/*.yaml) workflow=true ;;
    .bazelversion | */.bazelversion | .python-version | .vale.ini | mise.toml | MODULE.bazel | */MODULE.bazel | rules/pins/extensions.bzl) ;;
    *) return 1 ;;
    esac
    "${diff[@]}" --unified=0 -- "$path" |
      rule -Rse --argjson workflow "$workflow" 'include "renovate-approval"; pins($workflow)' >/dev/null || return 1
  done <"$directory/paths"
}

main() {
  local app_token=${APP_TOKEN:?} queue remaining queued numbers number pr head base activity suite latest reviews node
  unset APP_TOKEN
  api rules/branches/main | rule -e 'include "renovate-approval"; protected' >/dev/null ||
    {
      echo 'Main must dismiss stale approvals, require CI and use a merge queue.' >&2; return 1
    }
  queue=$(graphql -f 'query={repository(owner:"tbhb-dev",name:"afakt"){mergeQueue(branch:"main"){entries(first:5){totalCount nodes{pullRequest{number}}}}}}')
  remaining=$(jq -er '.data.repository.mergeQueue.entries.totalCount | [2, 5 - .] | min' <<<"$queue")
  ((remaining > 0)) || return 0
  queued=$(jq -c '[.data.repository.mergeQueue.entries.nodes[].pullRequest.number]' <<<"$queue")
  numbers=$(api "pulls?state=open&base=main&per_page=100" --paginate --slurp |
    rule -r --argjson queued "$queued" 'include "renovate-approval"; candidates($queued)')
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/renovate-approval.XXXXXXXX")
  trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$scratch"' EXIT
  git_run clone --bare --quiet --filter=blob:none --single-branch --branch main --no-tags "https://github.com/$repo.git" "$scratch/repo"
  while IFS= read -r number; do
    [[ $number =~ ^[1-9][0-9]*$ ]] || continue
    pr=$(api "pulls/$number")
    head=$(jq -er '.head.sha' <<<"$pr")
    if ! rule -e --arg head "$head" 'include "renovate-approval"; current($head)' <<<"$pr" >/dev/null; then
      hold "$number" "PR is not ready, conflict-free, and on main"
      continue
    fi
    base=$(jq -er '.base.sha' <<<"$pr")
    activity=$(jq -r '.head.ref | "refs/heads/" + . | @uri' <<<"$pr")
    api "activity?ref=$activity&direction=desc&per_page=100" --paginate --slurp | jq 'flatten' >"$scratch/activity"
    if ! api "compare/$base...$head?per_page=100" |
      rule -e --arg head "$head" --slurpfile activity "$scratch/activity" 'include "renovate-approval"; authors($head; $activity[0])' >/dev/null; then
      hold "$number" "commit authorship or push provenance is unverified"
      continue
    fi
    if ! diff_allowed "$scratch/repo" "$base" "$head"; then
      hold "$number" "diff contains changes outside dependency files and version pins"
      continue
    fi
    if ! suite=$(api "actions/workflows/ci.yml/runs?head_sha=$head&event=pull_request&per_page=1" |
      rule -er --arg head "$head" 'include "renovate-approval"; ci($head)') ||
      ! api "check-suites/$suite/check-runs?check_name=conclusion&per_page=100" |
      rule -e --arg head "$head" --argjson suite "$suite" 'include "renovate-approval"; conclusion($head; $suite)' >/dev/null; then
      hold "$number" "required CI check has not passed at this head"
      continue
    fi
    latest=$(api "pulls/$number")
    if ! rule -e --arg head "$head" --arg base "$base" 'include "renovate-approval"; current($head) and .base.sha == $base' <<<"$latest" >/dev/null; then
      continue
    fi
    reviews=$(api "pulls/$number/reviews?per_page=100" --paginate --slurp)
    if ! jq -e --arg head "$head" 'flatten | any(.[]; .user.login == "tbhb-dev-auto-reviews[bot]" and .state == "APPROVED" and .commit_id == $head)' <<<"$reviews" >/dev/null; then
      GH_TOKEN=$app_token api "pulls/$number/reviews" -f event=APPROVE -f "commit_id=$head" >/dev/null
    fi
    node=$(jq -er '.node_id' <<<"$latest")
    graphql -f 'query=mutation($pr:ID!,$head:GitObjectID!){enqueuePullRequest(input:{pullRequestId:$pr,expectedHeadOid:$head}){mergeQueueEntry{id}}}' -f "pr=$node" -f "head=$head" >/dev/null
    remaining=$((remaining - 1))
    ((remaining > 0)) || break
  done <<<"$numbers"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
  main
fi
