# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# All input is forge data, never a jq program.

def bot: .id == 289255489 and .type == "Bot";
def sha: type == "string" and test("^[0-9a-f]{40}$");
def protected:
  (map({key: .type, value: .parameters}) | from_entries) as $rules
  | ($rules | has("merge_queue"))
    and ($rules.pull_request.dismiss_stale_reviews_on_push == true)
    and ($rules.pull_request.require_last_push_approval == true)
    and ($rules.pull_request.required_approving_review_count >= 1)
    and any($rules.required_status_checks.required_status_checks[];
      .context == "conclusion" and .integration_id == 15368);
def current($head):
  (.user | bot) and .state == "open" and .draft == false
  and .head.sha == $head and (.head.sha | sha) and (.base.sha | sha)
  and .head.repo.full_name == "tbhb-dev/afakt"
  and .base.repo.full_name == "tbhb-dev/afakt" and .base.ref == "main"
  and .mergeable == true;
def authors($head; $activity):
  ($activity | map(select(.activity_type != "branch_deletion"))) as $pushes
  | ($pushes[0].after == $head)
    and all($pushes[]; .actor | bot)
    and (.commits | length > 0 and .[-1].sha == $head)
    and (.total_commits == (.commits | length))
    and all(.commits[];
      (.author | bot)
      and .commit.verification.verified == true
      and .commit.verification.reason == "valid"
      and (.parents | length == 1)
      and (.sha as $sha | any($pushes[]; .after == $sha)));
def ci($head):
  .workflow_runs[0]
  | select(.path == ".github/workflows/ci.yml" and .event == "pull_request"
      and .head_sha == $head and .conclusion == "success" and (.actor | bot))
  | .check_suite_id | select(type == "number");
def conclusion($head; $suite):
  .check_runs | length == 1 and all(.[];
    .name == "conclusion" and .head_sha == $head and .conclusion == "success"
    and .app.id == 15368 and .check_suite.id == $suite);
# These skip the release-age wait in renovate.json5, so a person reviews them.
# Semantic commits lowercase Renovate's [SECURITY] suffix. The body marks cover
# replacements and lock file maintenance, also inside a group.
def uncooled:
  (.title | ascii_downcase | contains("[security]"))
  or ((.body // "") | test("All locks refreshed|special PR that replaces"));
def candidates($queued):
  flatten | map(select((.user | bot) and (uncooled | not)))
  | map(select(.number as $number | $queued | index($number) | not))
  | sort_by(.number)
  | .[].number | select(type == "number" and . > 0);

# Preserve the dependency name and surrounding syntax. Only pin values may vary.
def version: "v?[0-9]+(\\.[0-9]+)+([-.][0-9A-Za-z]+)*";
def normalize($workflow):
  if $workflow then
    sub("^(?<prefix> *(- )?uses: [A-Za-z0-9_./-]+@)([a-f0-9]{40}|" + version
      + ")( +# " + version + ")? *$"; "\(.prefix)<pin>")
    | sub("^(?<prefix> *runs-on: (ubuntu|macos|windows)-)[0-9]+(\\.[0-9]+)?$";
      "\(.prefix)<pin>")
  else
    sub("^(?<prefix> *(sha256|integrity) *= \")[A-Za-z0-9+/=-]+(?<suffix>\".*)$";
      "\(.prefix)<pin>\(.suffix)")
    | sub("^(?<prefix> *[A-Za-z0-9_.-]+ *= [\"']?)" + version + "(?<suffix>[\"']?,? *)$";
      "\(.prefix)<pin>\(.suffix)")
    | sub("^(?<prefix> *bazel_dep\\(name = \"[A-Za-z0-9_.-]+\", version = \")" + version
      + "(?<suffix>\".*)$"; "\(.prefix)<pin>\(.suffix)")
    | sub("^" + version + "$"; "<pin>")
    | sub("^(?<prefix> *(urls? = \\[?\")?https://github.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/releases/download/)"
      + version + "(?<suffix>/[^ \"']+[\"']?[\\],]? *)$"; "\(.prefix)<pin>\(.suffix)")
  end;
def pins($workflow):
  split("\n@@ ") | .[1:] | length > 0 and all(.[];
    (split("\n") | .[1:]) as $lines
    | [$lines[] | select(startswith("-")) | .[1:] | normalize($workflow)] as $old
    | [$lines[] | select(startswith("+")) | .[1:] | normalize($workflow)] as $new
    | ($old | length > 0) and $old == $new);
