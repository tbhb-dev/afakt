#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# jq and GraphQL variables are literal program text; data uses --arg or -f.
# shellcheck disable=SC2016
set -euo pipefail

repo=tbhb-dev/afakt
policy=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
rule() { jq -L "$policy" "${@:2}" "include \"renovate-approval\"; $1"; }
api() { timeout 120 gh api "repos/$repo/$1" "${@:2}"; }
graphql() { timeout 120 gh api graphql "$@"; }
git_run() { timeout 120 git "$@"; }

# Only the review request receives the App token. This script never merges or
# queues: Renovate turns on the merge, and the approval is what releases it.
hold() {
  local body="<!-- renovate-approval --> Automatic Renovate approval held for human review: $2." existing id
  existing=$(api "issues/$1/comments?per_page=100" --paginate --slurp |
    jq -c 'flatten | map(select(.user.login == "github-actions[bot]" and (.body | startswith("<!-- renovate-approval -->")))) | first // empty')
  if [[ -z $existing ]]; then
    api "issues/$1/comments" -f "body=$body" >/dev/null
  elif jq -e --arg body "$body" '.body != $body' <<<"$existing" >/dev/null; then
    id=$(jq -er '.id | select(type == "number")' <<<"$existing")
    api "issues/comments/$id" --method PATCH -f "body=$body" >/dev/null
  fi
}

lock_paired() {
  local p=$1
  case $p in
  go.sum | */go.sum) has_path "${p%sum}mod" ;;
  mise.lock | */mise.lock) has_path "${p%.lock}.toml" ;;
  MODULE.bazel.lock | */MODULE.bazel.lock) has_path "${p%.lock}" || { [[ $p == MODULE.bazel.lock ]] && has_path rules/pins/extensions.bzl; } ;;
  pnpm-lock.yaml | */pnpm-lock.yaml) has_path "${p%pnpm-lock.yaml}package.json" || has_path "${p%pnpm-lock.yaml}*/package.json" || has_path "${p%pnpm-lock.yaml}pnpm-workspace.yaml" ;;
  uv.lock | */uv.lock) has_path "${p%uv.lock}pyproject.toml" || has_path "${p%uv.lock}*/pyproject.toml" ;;
  esac
}

diff_allowed() {
  local dir=$1 base=$2 head=$3 meta path old new status wf out rc=0 i
  local -a git=(git_run -C "$dir" --literal-pathspecs) metas=() paths=()
  local -a diff=("${git[@]}" diff --no-renames --no-ext-diff --no-textconv --no-color "$base...$head")
  "${git[@]}" fetch --quiet --no-tags --filter=blob:none origin "$base" "$head" || return 1
  "${diff[@]}" --raw -z -- >"$dir/paths" || return 1
  [[ -s $dir/paths ]] || return 1
  while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
    metas+=("$meta")
    paths+=("$path")
  done <"$dir/paths"
  has_path() {
    local p
    # shellcheck disable=SC2053
    for p in "${paths[@]}"; do [[ $p == $1 ]] && return 0; done
    return 1
  }
  for i in "${!paths[@]}"; do
    read -r old new _ _ status <<<"${metas[$i]:1}"
    path=${paths[$i]}
    [[ $old == 000000 || $old == 100644 ]] && [[ $new == 000000 || $new == 100644 ]] || return 1
    # Vendored code comes only with the module bump that generated it.
    if [[ $path == vendor/* ]]; then has_path go.mod && continue || return 1; fi
    [[ $status == M && $path != .github/workflows/renovate-approval.yml ]] || return 1
    wf=false
    : >"$dir/base"
    case $path in
    go.mod | */go.mod | package.json | */package.json | pyproject.toml | */pyproject.toml) continue ;;
    go.sum | */go.sum | mise.lock | */mise.lock | MODULE.bazel.lock | */MODULE.bazel.lock | pnpm-lock.yaml | */pnpm-lock.yaml | uv.lock | */uv.lock) lock_paired "$path" || rc=2 && continue ;;
    .github/workflows/*.yml | .github/workflows/*.yaml) wf=true ;;
    MODULE.bazel | */MODULE.bazel | rules/pins/extensions.bzl) "${git[@]}" show "$base:$path" >"$dir/base" || return 1 ;;
    .bazelversion | */.bazelversion | .python-version | .vale.ini | mise.toml | pnpm-workspace.yaml | */pnpm-workspace.yaml) ;;
    *) return 1 ;;
    esac
    out=$("${diff[@]}" --unified=0 -- "$path" |
      rule 'diff_verdict($wf; $src)' -Rsr --argjson wf "$wf" --rawfile src "$dir/base") || return 1
    case $out in ok) ;; digest) rc=2 ;; *) return 1 ;; esac
  done
  return "$rc"
}

main() {
  local app_token=${APP_TOKEN:?} queue remaining queued numbers number pr head base act suite reviews rc
  unset APP_TOKEN
  api rules/branches/main | rule protected -e >/dev/null ||
    (echo 'Main must dismiss stale approvals, require CI and use a merge queue.' >&2 && return 1)
  queue=$(graphql -f 'query={repository(owner:"tbhb-dev",name:"afakt"){mergeQueue(branch:"main"){entries(first:5){totalCount nodes{pullRequest{number}}}}}}')
  remaining=$(jq -er '.data.repository.mergeQueue.entries.totalCount | [2, 5 - .] | min' <<<"$queue")
  ((remaining > 0)) || return 0
  queued=$(jq -c '[.data.repository.mergeQueue.entries.nodes[].pullRequest.number]' <<<"$queue")
  numbers=$(api "pulls?state=open&base=main&per_page=100" --paginate --slurp |
    rule 'candidates($queued)' -r --argjson queued "$queued")
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/renovate-approval.XXXXXXXX")
  trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$scratch"' EXIT
  git_run clone --bare --quiet --filter=blob:none --single-branch --branch main --no-tags "https://github.com/$repo.git" "$scratch/repo"
  while IFS= read -r number; do
    [[ $number =~ ^[1-9][0-9]*$ ]] || continue
    pr=$(api "pulls/$number")
    # GitHub works out `mergeable` when somebody asks, and the first answer is null.
    if jq -e '.mergeable == null' <<<"$pr" >/dev/null; then
      sleep 5
      pr=$(api "pulls/$number")
    fi
    head=$(jq -er '.head.sha' <<<"$pr")
    if ! rule 'current($head)' -e --arg head "$head" <<<"$pr" >/dev/null; then
      hold "$number" "PR is not ready, conflict-free, and on main"
      continue
    fi
    base=$(jq -er '.base.sha' <<<"$pr")
    act=$(jq -r '.head.ref | "refs/heads/" + . | @uri' <<<"$pr")
    api "activity?ref=$act&direction=desc&per_page=100" --paginate --slurp | jq 'flatten' >"$scratch/activity"
    if ! api "compare/$base...$head?per_page=100" |
      rule 'authors($head; $activity[0])' -e --arg head "$head" --slurpfile activity "$scratch/activity" >/dev/null; then
      hold "$number" "commit authorship or push provenance is unverified"
      continue
    fi
    rc=0
    diff_allowed "$scratch/repo" "$base" "$head" || rc=$?
    ((rc == 2)) && continue
    if ((rc != 0)); then
      hold "$number" "diff contains changes outside dependency files and version pins"
      continue
    fi
    if ! suite=$(api "actions/workflows/ci.yml/runs?head_sha=$head&event=pull_request&per_page=1" |
      rule 'ci($head)' -er --arg head "$head") ||
      ! api "check-suites/$suite/check-runs?check_name=conclusion&per_page=100" |
      rule 'conclusion($head; $suite)' -e --arg head "$head" --argjson suite "$suite" >/dev/null; then
      hold "$number" "required CI check has not passed at this head"
      continue
    fi
    api "pulls/$number" | rule 'current($head) and .base.sha == $base' -e --arg head "$head" --arg base "$base" >/dev/null || continue
    reviews=$(api "pulls/$number/reviews?per_page=100" --paginate --slurp)
    jq -e --arg head "$head" 'flatten | any(.[]; .user.login == "tbhb-dev-auto-reviews[bot]" and .state == "APPROVED" and .commit_id == $head)' <<<"$reviews" >/dev/null && continue
    GH_TOKEN=$app_token api "pulls/$number/reviews" -f event=APPROVE -f "commit_id=$head" >/dev/null
    remaining=$((remaining - 1))
    ((remaining > 0)) || break
  done <<<"$numbers"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then main; fi
