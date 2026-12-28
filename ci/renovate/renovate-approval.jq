# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# All input is forge data, never a jq program.

def bot: .id == 289255489 and .type == "Bot";
def sha: type == "string" and test("^[0-9a-f]{40}$");
# Main can have several rulesets, and GitHub applies the strictest of each setting.
def protected:
  def one($type; f): any(.[]; .type == $type and (.parameters | f));
  one("merge_queue"; true) and one("pull_request"; .dismiss_stale_reviews_on_push == true)
    and one("pull_request"; .require_last_push_approval == true) and one("pull_request"; .required_approving_review_count >= 1)
    and one("required_status_checks"; any(.required_status_checks[];
      .context == "conclusion" and .integration_id == 15368));
def current($head):
  (.user | bot) and .state == "open" and .draft == false and .mergeable == true
  and .head.sha == $head and (.head.sha | sha) and (.base.sha | sha)
  and .head.repo.full_name == "tbhb-dev/afakt"
  and .base.repo.full_name == "tbhb-dev/afakt" and .base.ref == "main";
def authors($head; $activity):
  ($activity | map(select(.activity_type != "branch_deletion"))) as $pushes
  | ($pushes[0].after == $head) and all($pushes[]; .actor | bot)
    and (.commits | length > 0 and .[-1].sha == $head) and (.total_commits == (.commits | length))
    and all(.commits[]; (.author | bot) and .commit.verification.verified == true
      and .commit.verification.reason == "valid" and (.parents | length == 1)
      and (.sha as $s | any($pushes[]; .after == $s)));
def ci($head):
  .workflow_runs[0] | select(.path == ".github/workflows/ci.yml" and .event == "pull_request"
    and .head_sha == $head and .conclusion == "success" and (.actor | bot))
  | .check_suite_id | select(type == "number");
def conclusion($head; $suite):
  .check_runs | length == 1 and all(.[]; .name == "conclusion" and .head_sha == $head
    and .conclusion == "success" and .app.id == 15368 and .check_suite.id == $suite);
# Uncooled updates skip the release-age wait in renovate.json5; a person reviews them.
def uncooled:
  (.title | ascii_downcase | contains("[security]"))
  or ((.body // "") | test("All locks refreshed|special PR that replaces"));
def candidates($queued):
  flatten | map(select((.user | bot) and (uncooled | not)))
  | map(select(.number as $n | $queued | index($n) | not))
  | sort_by(.number) | .[].number | select(type == "number" and . > 0);
# Only pin values may vary. Return "ok", "digest" (no version change), or "hold".
def version: "v?[0-9]+(\\.[0-9]+)+([-.][0-9A-Za-z]+)*";
def uses_match: first(capture("^(?<p> *(- )?uses: [A-Za-z0-9_./-]+@)(?<r>[a-f0-9]{40}|" + version + ")(?: +# +(?<v>" + version + "))? *$"), null);
def img_match: first((capture("^(?<p> *(- )?(?:image: )?[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+)(?:(?::(?<t>[A-Za-z0-9_.-]+))?@(?<d>sha256:[0-9a-f]{64})|:(?<v>v?[0-9][A-Za-z0-9_.-]*)) *$") | {p, t: (.t // .v), d}), null);
def dig_match: first(capture("^(?<p> *(?:sha256|integrity) *= \")(?<v>[A-Za-z0-9+/=-]*)(?<s>\".*)$"), capture("^(?<p> *digest *= \")(?<v>sha256:[0-9a-f]{64}|)(?<s>\".*)$"), null);
def rel_match: first(capture("^(?<p> *(?:urls? = \\[?\")?https://github.com/(?<repo>[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/releases/download/)(?<t>" + version + ")/(?<f>[^ \"',]+)(?<s>[\"']?\\]?,?(?: *\\\\)? *)$"), null);
def dugite_norm($t): first((capture("^dugite-native-(?<fv>v[0-9]+(\\.[0-9]+)+)-[0-9a-f]{7,40}(?<e>-[A-Za-z]+-[A-Za-z0-9]+\\.tar\\.gz)$") | select(.fv as $fv | $t == $fv or ($t | startswith($fv + "-"))) | "dugite-native-<pin>\(.e)"), .);
# The versions on a line. A release URL counts by its tag, not by its asset name.
def versions:
  rel_match as $u | img_match as $i
  | if $u then [$u.t] elif $i.t then [$i.t]
    else [match(version; "g").string, (capture("^ *runs-on: [a-z]+-(?<n>[0-9]+)$").n)] end;
def older($o; $n):
  [$o, $n | versions | map([scan("[0-9]+") | tonumber])] as [$a, $b]
  | any(range([$a, $b] | map(length) | min); $b[.] < $a[.]);
def normalize($wf):
  if $wf then (uses_match // img_match) as $m
    | if $m then "\($m.p)<pin>" else sub("^(?<p> *runs-on: (ubuntu|macos|windows)-)[0-9]+(\\.[0-9]+)?$"; "\(.p)<pin>") end
  else (dig_match) as $d | (rel_match) as $u
    | if $d then "\($d.p)<pin>\($d.s)"
      elif $u then "\($u.p)<pin>/\(if $u.repo == "desktop/dugite-native" then ($u.f | dugite_norm($u.t)) else $u.f end)\($u.s)"
      else sub("^(?<p> *(?:[A-Za-z0-9_.-]+|\"[^\"]+\"|'[^']+') *= [\"']?)" + version + "(?<s>[\"']?,? *)$"; "\(.p)<pin>\(.s)")
        | sub("^(?<p> *bazel_dep\\(name = \"[A-Za-z0-9_.-]+\", version = \")" + version + "(?<s>\".*)$"; "\(.p)<pin>\(.s)")
        | sub("^" + version + "$"; "<pin>")
        # An indented YAML entry, such as a pnpm override or catalog version.
        | sub("^(?<p> +(\"[^\"]*\"|'[^']*'|[^ :\"'#]+): +[\"']?[\\^~]?)" + version + "(?<s>[\"']?)$"; "\(.p)<pin>\(.s)") end end;
def blocks:
  split("\n") | reduce .[] as $l ({d: 0, b: 0, ids: []};
    ($l | gsub("[^()\\[\\]]"; "") | split("") | map(if . == "(" or . == "[" then 1 else -1 end) | add // 0) as $n
    | ([0, .d + $n] | max) as $nd | {d: $nd, b: (if $nd == 0 then .b + 1 else .b end), ids: (.ids + [.b])}) | .ids;
def pair_verdict($o; $n):
  ($o | uses_match) as $ou | ($n | uses_match) as $nu | ($o | img_match) as $oi | ($n | img_match) as $ni
  | if $ou and $nu and ($ou.r | sha) and ($nu.r | sha) and $ou.r != $nu.r then
      if $ou.v != null and $nu.v != null and $ou.v != $nu.v then "ok" else "digest" end
    elif $oi and $ni and $oi.d != null and $ni.d == null then "hold"
    elif $oi and $ni and $oi.d != null and $ni.d != null and $oi.d != $ni.d then
      if $oi.t != null and $ni.t != null and $oi.t != $ni.t then "ok" else "digest" end
    else "ok" end;
def combine: if any(.[]; . == "hold") then "hold" elif any(.[]; . == "digest") then "digest" else "ok" end;
def diff_verdict($wf; $src):
  (split("\n@@ ") | .[1:]) as $hunks | if ($hunks | length) == 0 then "hold"
  elif $wf then [$hunks[] | (split("\n") | .[1:]) as $ls
    | [$ls[] | select(startswith("-")) | .[1:]] as $o | [$ls[] | select(startswith("+")) | .[1:]] as $n
    | if ($o | length) == 0 or ($o | map(normalize(true))) != ($n | map(normalize(true)))
        or any(range($o | length); older($o[.]; $n[.])) then "hold"
      else [range($o | length) | pair_verdict($o[.]; $n[.])] | combine end] | combine
  else (if $src == "" then [] else ($src | blocks) end) as $ids
    | [range($hunks | length) as $h | $hunks[$h] | (capture("^-(?<l>[0-9]+)").l | tonumber) as $st | (split("\n") | .[1:]) as $ls
      | [$ls[] | select(startswith("-")) | .[1:]] as $o | [$ls[] | select(startswith("+")) | .[1:]] as $n
      | if ($o | length) == 0 then if ($n | length) > 0 and all($n[]; (dig_match) as $d | $d != null and $d.v != "") then [] else ["hold"] end
        elif ($o | map(normalize(false))) != ($n | map(normalize(false)))
          or any(range($o | length); older($o[.]; $n[.])) then ["hold"]
        else [range($o | length) as $i | (if $src == "" then $h else ($ids[$st - 1 + $i] // $h) end) as $b
          | ($o[$i] | dig_match) as $od | ($n[$i] | dig_match) as $nd
          | ($o[$i] | rel_match) as $ou | ($n[$i] | rel_match) as $nu
          | if $od and $nd then if $od.v != "" and $nd.v == "" then "hold"
              elif $od.v != "" and $nd.v != "" and $od.v != $nd.v then {b: $b, k: "d"} else empty end
            elif $ou and $nu and $ou.t == $nu.t and $o[$i] != $n[$i] then "hold"
            elif $o[$i] != $n[$i] then {b: $b, k: "v"} else empty end] end] | add as $ev
    | if any($ev[]; . == "hold") then "hold"
      elif any($ev[] | select(type == "object" and .k == "d"); .b as $b | any($ev[]; type == "object" and .k == "v" and .b == $b) | not) then "digest"
      else "ok" end end;
