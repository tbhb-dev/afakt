#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# shellcheck source=.github/renovate-approval.sh disable=SC1091
source .github/renovate-approval.sh
# shellcheck disable=SC2016
check() { rule "$1" -e >/dev/null; }
head=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa base=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
d1=sha256:1111111111111111111111111111111111111111111111111111111111111111 d2=sha256:2222222222222222222222222222222222222222222222222222222222222222
h1=1111111111111111111111111111111111111111111111111111111111111111 h2=2222222222222222222222222222222222222222222222222222222222222222
bot='{"id":289255489,"type":"Bot"}'
pr=$(jq -n --argjson bot "$bot" --arg head "$head" --arg base "$base" '{user:$bot,state:"open",draft:false,mergeable:true,node_id:"PR_1",head:{sha:$head,ref:"renovate/dependency",repo:{full_name:"tbhb-dev/afakt"}},base:{sha:$base,ref:"main",repo:{full_name:"tbhb-dev/afakt"}}}')
# shellcheck disable=SC2016
rules='[{"type":"merge_queue","parameters":{}},{"type":"pull_request","parameters":{"dismiss_stale_reviews_on_push":true,"require_last_push_approval":true,"required_approving_review_count":1}},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"conclusion","integration_id":15368}]}}]'
check 'protected and (.[1].parameters.dismiss_stale_reviews_on_push = false | protected | not)' <<<"$rules"
check "current(\"$head\") and (.head.sha = \"$base\" | current(\"$head\") | not) and (.user.id = 42 | current(\"$head\") | not)" <<<"$pr"
queue=$(jq -n --argjson pr "$pr" '[{title:"normal"},{title:"a [security]"},{title:"A [SECURITY]"},{title:"group",body:"All locks refreshed"},{title:"group",body:"This is a special PR that replaces a"},{title:"queued"}] | to_entries | map($pr + .value + {number:(.key + 1)})')
check '[candidates([6])] == [1]' <<<"$queue"
commits=$(jq -n --argjson bot "$bot" --arg head "$head" --arg base "$base" '{total_commits:1,commits:[{sha:$head,author:$bot,parents:[$base],commit:{verification:{verified:true,reason:"valid"}}}]}')
activity=$(jq -n --argjson bot "$bot" --arg head "$head" '[{actor:$bot,after:$head,activity_type:"push"}]')
check "authors(\"$head\"; $activity) and (.commits[0].author.id = 42 | authors(\"$head\"; $activity) | not) and (.commits[0].commit.verification.verified = false | authors(\"$head\"; $activity) | not) and (authors(\"$head\"; ($activity | .[0].actor.id = 42)) | not) and (.total_commits = 2 | authors(\"$head\"; $activity) | not)" <<<"$commits"
run=$(jq -n --argjson bot "$bot" --arg head "$head" '{workflow_runs:[{path:".github/workflows/ci.yml",event:"pull_request",head_sha:$head,conclusion:"success",actor:$bot,check_suite_id:8}]}')
check "ci(\"$head\") == 8" <<<"$run"
! check "ci(\"$base\")" <<<"$run" || exit 1
checks=$(jq -n --arg head "$head" '{check_runs:[{name:"conclusion",head_sha:$head,conclusion:"success",app:{id:15368},check_suite:{id:8}}]}')
check "conclusion(\"$head\"; 8) and (conclusion(\"$base\"; 8) | not) and (conclusion(\"$head\"; 9) | not) and (.check_runs[0].app.id = 42 | conclusion(\"$head\"; 8) | not)" <<<"$checks"

scratch=$(mktemp -d "${TMPDIR:-/tmp}/renovate-approval-test.XXXXXXXX")
trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$scratch"' EXIT
repo=$scratch/source
git init --quiet "$repo"
git -C "$repo" config user.name Fixture && git -C "$repo" config user.email fixture@example.invalid && git -C "$repo" config commit.gpgsign false
mkdir -p "$repo/.github/workflows" "$repo/docs"
printf 'go 1.25\n' >"$repo/go.mod" && printf 'example h1:aaa\n' >"$repo/go.sum"
printf 'lockfileVersion: 9\n' >"$repo/pnpm-lock.yaml" && printf '{"name":"docs"}\n' >"$repo/docs/package.json"
cat >"$repo/.github/workflows/ci.yml" <<EOF
  uses: actions/checkout@$head # v7.0.0
  uses: actions/setup-go@$head # v5.0.0
  uses: actions/cache@$head
  uses: actions/upload-artifact@v4.0.0
  image: ghcr.io/org/app:1.2.3@$d1
  ghcr.io/renovatebot/renovate:45.43.4@$d1
  image: gcr.io/org/bare@$d1
  image: ghcr.io/org/pin:1.0.0
EOF
cat >"$repo/MODULE.bazel" <<EOF
http_archive(name = "a",
    sha256 = "$h1",
    strip_prefix = "a",
    url = "https://github.com/o/a/releases/download/v1.0.0/a.tar.gz",
)
http_file(name = "b",
    sha256 = "$h1",
    url = "https://github.com/o/b/releases/download/v2.0.0/b.zip",
)
http_file(name = "c",
    sha256 = "",
    url = "https://github.com/o/c/releases/download/v3.0.0/c.zip")
http_file(name = "d",
    url = "https://github.com/o/d/releases/download/v4.0.0/d.zip")
oci.pull(name = "distroless",
    digest = "$d1",
    image = "gcr.io/distroless/static-debian13")
http_archive(name = "git",
    sha256 = "$h1",
    url = "https://github.com/desktop/dugite-native/releases/download/v2.56.1/dugite-native-v2.56.1-238326e-macOS-arm64.tar.gz",
)
EOF
git -C "$repo" add . && git -C "$repo" commit --quiet -m base
before=$(git -C "$repo" rev-parse HEAD)
git clone --quiet --bare "$repo" "$scratch/repo"
expect_rc() {
  local want=$1 got=0 after
  find "$repo" -name '*.bak' -delete
  git -C "$repo" add -A && git -C "$repo" commit --quiet -m case
  after=$(git -C "$repo" rev-parse HEAD)
  diff_allowed "$scratch/repo" "$before" "$after" || got=$?
  git -C "$repo" reset --quiet --hard "$before" && git -C "$repo" clean --quiet -fd
  [[ $got -eq $want ]] || (echo "case expected $want, got $got" >&2 && exit 1)
}
# Allowed: version+digest bumps (incl. across strip_prefix), dugite-native, first pins, and lockfiles with manifests.
sed -i.bak -e "s|checkout@$head # v7.0.0|checkout@$base # v8.0.0|" -e "s|upload-artifact@v4.0.0|upload-artifact@$base # v4.0.0|" \
  -e "s|app:1.2.3@$d1|app:1.2.4@$d2|" -e "s|pin:1.0.0|pin:1.0.0@$d1|" "$repo/.github/workflows/ci.yml"
sed -i.bak "s|go 1.25|go 1.26|" "$repo/go.mod" && sed -i.bak "s|h1:aaa|h1:bbb|" "$repo/go.sum"
sed -i.bak "s|9|10|" "$repo/pnpm-lock.yaml" && sed -i.bak "s|docs|docs2|" "$repo/docs/package.json"
sed -i.bak -e "s|sha256 = \"$h1\"|sha256 = \"$h2\"|" -e "s|v1.0.0|v1.1.0|" -e "s|v2.0.0|v2.1.0|" \
  -e "s|v2.56.1/dugite-native-v2.56.1-238326e|v2.56.1-1/dugite-native-v2.56.1-43cd244|" \
  -e "s|sha256 = \"\"|sha256 = \"$h2\"|" -e "/name = \"d\",/a\\    sha256 = \"$h2\"," "$repo/MODULE.bazel"
expect_rc 0
# Disallowed (hold = 1): workflow script, symlink, container digest removal, same-tag or mismatched dugite-native, hold over digest.
echo "  run: script" >>"$repo/.github/workflows/ci.yml" && expect_rc 1
ln -s /tmp "$repo/go.mod.link" && expect_rc 1
sed -i.bak "s|app:1.2.3@$d1|app:1.2.3|" "$repo/.github/workflows/ci.yml" && expect_rc 1
sed -i.bak -e "/name = \"git\"/,/)/{s|$h1|$h2|;s|238326e|43cd244|;}" "$repo/MODULE.bazel" && expect_rc 1
sed -i.bak -e "/name = \"git\"/,/)/{s|$h1|$h2|;s|v2.56.1/dugite-native-v2.56.1-238326e|v2.56.1-1/dugite-native-v2.56.0-43cd244|;}" "$repo/MODULE.bazel" && expect_rc 1
sed -i.bak "s|h1:aaa|h1:bbb|" "$repo/go.sum" && echo "  run: script" >>"$repo/.github/workflows/ci.yml" && expect_rc 1
# Digest-only (skip = 2): action SHA, MODULE.bazel sha256, container digests, orphan lockfiles, and groups.
sed -i.bak "s|checkout@$head # v7.0.0|checkout@$base # v7.0.0|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak "s|cache@$head|cache@$base|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak -e "s|checkout@$head # v7.0.0|checkout@$base # v8.0.0|" -e "s|setup-go@$head # v5.0.0|setup-go@$base # v5.0.0|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak "s|app:1.2.3@$d1|app:1.2.3@$d2|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak "s|renovate:45.43.4@$d1|renovate:45.43.4@$d2|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak "s|bare@$d1|bare@$d2|" "$repo/.github/workflows/ci.yml" && expect_rc 2
sed -i.bak "s|digest = \"$d1\"|digest = \"$d2\"|" "$repo/MODULE.bazel" && expect_rc 2
sed -i.bak "/name = \"b\"/,/)/s|$h1|$h2|" "$repo/MODULE.bazel" && expect_rc 2
sed -i.bak "/name = \"git\"/,/)/s|$h1|$h2|" "$repo/MODULE.bazel" && expect_rc 2
sed -i.bak "s|h1:aaa|h1:bbb|" "$repo/go.sum" && expect_rc 2
sed -i.bak "s|9|10|" "$repo/pnpm-lock.yaml" && expect_rc 2
sed -i.bak "s|go 1.25|go 1.26|" "$repo/go.mod" && sed -i.bak "/name = \"b\"/,/)/s|$h1|$h2|" "$repo/MODULE.bazel" && expect_rc 2
sed -i.bak -e "/name = \"a\"/,/)/{s|$h1|$h2|;s|v1.0.0|v1.1.0|;}" -e "s|h1:aaa|h1:bbb|" "$repo/MODULE.bazel" "$repo/go.sum" && expect_rc 2
sed -i.bak -e "/name = \"a\"/,/)/{s|$h1|$h2|;s|v1.0.0|v1.1.0|;}" -e "/name = \"b\"/,/)/s|$h1|$h2|" "$repo/MODULE.bazel" && expect_rc 2

# Stand-ins: PR 1 is security, PR 2 is normal, PR 3 is digest-only.
# Only PR 2 gets a review and queue entry; any comment write hits *) exit 1.
fixture_pr=$pr fixture_activity=$activity fixture_head=$head
api() {
  case $1 in
  rules/branches/main) echo "$rules" ;;
  pulls\?*) jq -n --argjson pr "$fixture_pr" '[[$pr+{number:1,title:"fix [security]"},$pr+{number:2,title:"fix"},$pr+{number:3,title:"chore: bump"}]]' ;;
  pulls/[123]) jq -n --argjson pr "$fixture_pr" --arg n "${1#pulls/}" '$pr+{number:($n|tonumber)}' ;;
  activity\?*) jq -n --argjson activity "$fixture_activity" '[$activity]' ;;
  compare/*) echo "$commits" ;;
  actions/workflows/*) echo "$run" ;;
  check-suites/*) echo "$checks" ;;
  pulls/[123]/reviews\?*) echo '[]' ;;
  pulls/[123]/reviews) [[ $GH_TOKEN == approver && $* == *"commit_id=$fixture_head"* ]] && echo "$1" >>"$log" || exit 1 ;;
  *) exit 1 ;;
  esac
}
graphql() {
  if [[ $* == *enqueuePullRequest* ]]; then
    [[ $GH_TOKEN == job && $* == *"head=$fixture_head"* ]] && echo queue >>"$log" || exit 1
  else echo '{"data":{"repository":{"mergeQueue":{"entries":{"totalCount":3,"nodes":[]}}}}}'; fi
}
git_run() { :; }
diff_allowed() { [[ $number == 3 ]] && return 2 || return 0; }
log=$scratch/actions
export GH_TOKEN=job APP_TOKEN=approver
(main)
[[ $(<"$log") == $'pulls/2/reviews\nqueue' ]]
