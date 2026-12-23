#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# shellcheck source=.github/renovate-approval.sh disable=SC1091
source .github/renovate-approval.sh
# shellcheck disable=SC2016
check() {
  rule -e 'include "renovate-approval"; '"$1" >/dev/null
}

head=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
base=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
bot='{"id":289255489,"type":"Bot"}'
pr=$(jq -n --argjson bot "$bot" --arg head "$head" --arg base "$base" '
  {user:$bot,state:"open",draft:false,mergeable:true,node_id:"PR_1",
    head:{sha:$head,ref:"renovate/dependency",repo:{full_name:"tbhb-dev/afakt"}},
    base:{sha:$base,ref:"main",repo:{full_name:"tbhb-dev/afakt"}}}')
# shellcheck disable=SC2016
rules='[
  {"type":"merge_queue","parameters":{}},
  {"type":"pull_request","parameters":{"dismiss_stale_reviews_on_push":true,"require_last_push_approval":true,"required_approving_review_count":1}},
  {"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"conclusion","integration_id":15368}]}}
]'
check protected <<<"$rules"
check '.[1].parameters.dismiss_stale_reviews_on_push = false | protected | not' <<<"$rules"
check "current(\"$head\")" <<<"$pr"
check ".head.sha = \"$base\" | current(\"$head\") | not" <<<"$pr"
check ".user.id = 42 | current(\"$head\") | not" <<<"$pr"
queue=$(jq -n --argjson pr "$pr" '[{title:"normal"},{title:"a [security]"},{title:"A [SECURITY]"},
  {title:"group",body:"All locks refreshed"},{title:"group",body:"This is a special PR that replaces a"},
  {title:"queued"}] | to_entries | map($pr + .value + {number:(.key + 1)})')
check '[candidates([6])] == [1]' <<<"$queue"

commits=$(jq -n --argjson bot "$bot" --arg head "$head" --arg base "$base" '
  {total_commits:1,commits:[{sha:$head,author:$bot,parents:[$base],
    commit:{verification:{verified:true,reason:"valid"}}}]}')
activity=$(jq -n --argjson bot "$bot" --arg head "$head" '[{actor:$bot,after:$head,activity_type:"push"}]')
check "authors(\"$head\"; $activity)" <<<"$commits"
check ".commits[0].author.id = 42 | authors(\"$head\"; $activity) | not" <<<"$commits"
check ".commits[0].commit.verification.verified = false | authors(\"$head\"; $activity) | not" <<<"$commits"
check "authors(\"$head\"; ($activity | .[0].actor.id = 42)) | not" <<<"$commits"
check ".total_commits = 2 | authors(\"$head\"; $activity) | not" <<<"$commits"

run=$(jq -n --argjson bot "$bot" --arg head "$head" '
  {workflow_runs:[{path:".github/workflows/ci.yml",event:"pull_request",
    head_sha:$head,conclusion:"success",actor:$bot,check_suite_id:8}]}')
check "ci(\"$head\") == 8" <<<"$run"
! check "ci(\"$base\")" <<<"$run" || exit 1
checks=$(jq -n --arg head "$head" '{check_runs:[{name:"conclusion",head_sha:$head,
  conclusion:"success",app:{id:15368},check_suite:{id:8}}]}')
check "conclusion(\"$head\"; 8)" <<<"$checks"
check "conclusion(\"$base\"; 8) | not" <<<"$checks"
check "conclusion(\"$head\"; 9) | not" <<<"$checks"
check ".check_runs[0].app.id = 42 | conclusion(\"$head\"; 8) | not" <<<"$checks"

scratch=$(mktemp -d "${TMPDIR:-/tmp}/renovate-approval-test.XXXXXXXX")
trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$scratch"' EXIT
git init --quiet "$scratch/source"
git -C "$scratch/source" config user.name "Fixture"
git -C "$scratch/source" config user.email "fixture@example.invalid"
git -C "$scratch/source" config commit.gpgsign false
mkdir -p "$scratch/source/.github/workflows"
echo "go 1.25" >"$scratch/source/go.mod"
echo "  uses: actions/checkout@$head # v7.0.0" >"$scratch/source/.github/workflows/ci.yml"
git -C "$scratch/source" add .
git -C "$scratch/source" commit --quiet -m base
before=$(git -C "$scratch/source" rev-parse HEAD)
echo "go 1.26" >"$scratch/source/go.mod"
echo "  uses: actions/checkout@$base # v8.0.0" >"$scratch/source/.github/workflows/ci.yml"
git -C "$scratch/source" commit --quiet -am update
after=$(git -C "$scratch/source" rev-parse HEAD)
git clone --quiet --bare "$scratch/source" "$scratch/repo"
diff_allowed "$scratch/repo" "$before" "$after"
echo "  run: script" >>"$scratch/source/.github/workflows/ci.yml"
git -C "$scratch/source" commit --quiet -am script
after=$(git -C "$scratch/source" rev-parse HEAD)
! diff_allowed "$scratch/repo" "$before" "$after" || exit 1
git -C "$scratch/source" reset --quiet --hard "$before"
ln -s /tmp "$scratch/source/go.mod.link"
git -C "$scratch/source" add go.mod.link
git -C "$scratch/source" commit --quiet -m link
after=$(git -C "$scratch/source" rev-parse HEAD)
! diff_allowed "$scratch/repo" "$before" "$after" || exit 1

# Exercise the write sequence only against stand-ins.
fixture_pr=$pr
fixture_activity=$activity
fixture_head=$head
api() {
  case $1 in
  rules/branches/main) echo "$rules" ;;
  # Both updates are green. Only the normal one, number 2, may get writes.
  pulls\?*) jq -n --argjson pr "$fixture_pr" '[[$pr + {number:1,title:"fix [security]"}, $pr + {number:2,title:"fix"}]]' ;;
  pulls/[12]) echo "$fixture_pr" ;;
  activity\?*) jq -n --argjson activity "$fixture_activity" '[$activity]' ;;
  compare/*) echo "$commits" ;;
  actions/workflows/*) echo "$run" ;;
  check-suites/*) echo "$checks" ;;
  pulls/[12]/reviews\?*) echo '[]' ;;
  pulls/[12]/reviews)
    [[ $GH_TOKEN == approver && $* == *"commit_id=$fixture_head"* ]] || exit 1
    echo "$1" >>"$log"
    ;;
  *) exit 1 ;;
  esac
}
graphql() {
  if [[ $* == *enqueuePullRequest* ]]; then
    [[ $GH_TOKEN == job && $* == *"head=$fixture_head"* ]] || exit 1
    echo queue >>"$log"
  else
    echo '{"data":{"repository":{"mergeQueue":{"entries":{"totalCount":3,"nodes":[]}}}}}'
  fi
}
git_run() { :; }
diff_allowed() { :; }
log=$scratch/actions
export GH_TOKEN=job APP_TOKEN=approver
# main owns its own scratch and trap.
(main)
writes=$(cat "$log")
[[ $writes == $'pulls/2/reviews\nqueue' ]]
