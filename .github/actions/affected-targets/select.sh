#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Chooses the Bazel test targets that the change from BASE_SHA to HEAD_SHA can
# affect, with target-determinator (TD). When the script can't decide, it
# selects the root workspace. Every path ends in finish,
# which restores HEAD_SHA, verifies a clean checkout after running tools,
# and writes the outputs and a job summary. Without a checkout to verify,
# the script fails.
set -euo pipefail

# A directory of its own for each run, so a second run in the job leaves the
# first run's file alone.
out=$(mktemp -d "${RUNNER_TEMP:?}/affected-targets.XXXXXXXX")
file=$out/targets.txt
log=$out/target-determinator.log
changed=$out/changed
want='' ran=''

# die MESSAGE: fail the step, for a checkout the script can't verify or
# restore, or bazel-opts it can't split.
die() {
  echo "affected-targets: $*; stopping" >&2
  exit 1
}

# rand: 32 random hex digits, for a delimiter or token no input can guess.
rand() { od -An -N16 -tx1 /dev/urandom | tr -d ' \n'; }

# show: the one way the script prints text that can hold a file name or a
# log from the change. Each line of stdin gets a prefix and a newline, with
# workflow commands stopped, so neither form of command and no unfinished
# last line can reach the runner or swallow the resume token.
show() {
  local token
  token=$(rand)
  echo "::stop-commands::$token"
  awk '{ print "  | " $0 }' || true
  echo "::$token::"
}

# clean: the tree and every submodule hold no change, untracked files
# included whatever status.showUntrackedFiles says, and no index entry is
# marked assume-unchanged (a lowercase tag) or skip-worktree (`S`), which
# hides a change from git status. Git's errors go nowhere, since a
# submodule's path can hold a workflow command.
clean() {
  local changes flags
  changes=$(git status --porcelain --untracked-files=all --ignore-submodules=none 2>/dev/null) &&
    [[ -z $changes ]] && flags=$(git ls-files -v --recurse-submodules :/ 2>/dev/null) &&
    ! grep -q '^[[:lower:]S]' <<<"$flags"
}

# at_head: HEAD is the event's head and, once a tool has run, the checkout is
# clean, since a stopped checkout can leave the base's content under the head.
at_head() {
  local now
  now=$(git rev-parse HEAD 2>/dev/null) && [[ $now == "$want" ]] || return
  [[ -z $ran ]] || clean
}

# ensure_head: put the checkout back on the commit the event tests, by force
# once a tool has run. Git's messages go through show; pipefail keeps its
# status.
ensure_head() {
  ! at_head || return 0
  echo "affected-targets: checking out the event's head $want" >&2
  git checkout -q ${ran:+-f} --detach "$want" 2>&1 | show >&2 || return
  [[ -z $ran ]] || git submodule update -q --recursive --force 2>&1 | show >&2 || return
  at_head
}

# profiles: where the time of each Bazel command of the selection went, from the
# profiles in the output base. The CPU and network figures are the machine's, so
# they hold what else the job did meanwhile.
profiles() {
  local base cpus
  cpus=$(nproc) || return 0
  base=$(deadline 60 "${isolate[@]}" bazel info output_base 2>/dev/null) || return 0
  echo "Bazel's profiles after $((SECONDS - start)) s of selection, $cpus processors:"
  gzip -dc "$base"/command-*.profile.gz | jq -rn '
    def r: . * 10 | round / 10;
    def s: . / 1e6 | r;
    def mean: if length == 0 then 0 else add / length end;
    def wall: reduce sort[] as [$from, $to] ([0, 0];
      if $to > .[1] then [.[0] + $to - ([$from, .[1]] | max), $to] else . end) | .[0];
    def counter($name): [.[] | select(.ph == "C" and .name == $name) | .args[] | tonumber];
    [inputs | .otherData.profile_start_ts as $at | .traceEvents
      | ([.[] | select(.ts) | .ts + (.dur // 0)] | max) as $end
      | [.[] | select(.cat == "build phase marker")] as $marks
      | [.[] | select(.cat == "Fetching repository" and .dur > 50000)] as $fetches
      | {$at, text: [
          "\($end | s) s. Phases: \([range($marks | length) as $i
            | "\($marks[$i].name) \(($marks[$i + 1].ts // $end) - $marks[$i].ts | s)"] | join(", "))",
          if $end > 1e6 then "  a fetch ran for \($fetches | map([.ts, .ts + .dur]) | wall | s) s, \($fetches | length) above 50 ms; processors: Bazel \(counter("CPU usage (Bazel)") | mean | r), machine \(counter("CPU usage (total)") | mean | r); received \(counter("Network Down usage (total)") | (add // 0) / 8 | round) MB; GC \([.[] | select(.cat == "gc notification") | .dur] | add // 0 | s) s" else empty end,
          if $end > 5e6 then ($fetches | sort_by(-.dur)[:8][]
            | "    \(.dur | s) s from \(.ts | s): \(.name[:100])") else empty end]}]
    | sort_by(.at) | .[0].at as $first | .[] | "at \((.at - $first) / 1000 | r) s: \(.text | join("\n"))"'
}

# finish MODE REASON: MODE is `all` or `selected`. REASON can hold a changed
# path, so it loses control characters here and Markdown in the summary. A
# selection holds only for the clean head the tools analyzed, so finish
# never repairs the checkout under one and falls back instead.
finish() {
  [[ $1 == all ]] || at_head || set -- all 'the checkout changed while the tools ran'
  local all=false count line reason=${2//[[:cntrl:]]/?} delim
  ensure_head || die "can't restore a clean checkout of the event's head $want"
  if [[ $1 == all ]]; then
    all=true count=all line="Running every target in the root workspace: "
    printf '%s\n' //... >"$file"
  else
    count=$(grep -c . "$file" || true) line="Selected $count targets: "
  fi
  # A random delimiter, which no target line can match by chance.
  delim=EOF_$(rand)
  {
    echo "all=$all"
    echo "count=$count"
    echo "reason=$reason"
    echo "file=$file"
    echo "targets<<$delim"
    cat "$file"
    echo "$delim"
  } >>"${GITHUB_OUTPUT:?}"
  line+=$(printf '%s' "$reason" | LC_ALL=C sed 's/[[:punct:]]/\\&/g')
  printf '### Affected Bazel targets\n\n%s\n' "$line" >>"${GITHUB_STEP_SUMMARY:-/dev/null}"
  echo "affected-targets: $count: $reason" | show
  # Only a summary, so its failure changes nothing.
  [[ -z $ran ]] || profiles 2>&1 | show || true
  exit 0
}

# deadline SECONDS COMMAND...: run COMMAND in a process group of its own,
# with status 124 like timeout(1) when it runs past SECONDS. The group gets
# TERM at the deadline, KILL 60 seconds later, and KILL once COMMAND exits,
# so no child it left running can check out the base after finish restores
# the event's head. The watchdog has a group of its own too, so one kill
# stops it and its sleep.
deadline() {
  local pid dog status=0 _
  rm -f "$out/expired"
  set -m
  "${@:2}" </dev/null &
  pid=$!
  (sleep "$1" && : >"$out/expired" && kill -TERM -- "-$pid" && sleep 60 && kill -KILL -- "-$pid") \
    </dev/null >/dev/null 2>&1 &
  dog=$!
  set +m
  { wait "$pid"; } 2>/dev/null || status=$?
  kill -KILL -- "-$dog" "-$pid" 2>/dev/null || true
  wait "$dog" 2>/dev/null || true
  for _ in {1..50}; do
    kill -0 -- "-$pid" 2>/dev/null || break
    sleep 0.1
  done
  [[ ! -e $out/expired ]] || status=124
  return "$status"
}

head=$(git rev-parse HEAD 2>/dev/null) || die "no Git checkout, so the event's head can't be verified"
[[ ${BAZEL_OPTS:-} != *$'\n'* ]] || die 'bazel-opts must be one line'
want=${HEAD_SHA:-$head}
[[ -n ${HEAD_SHA:-} ]] || finish all "no event head to check the checkout $head against"

# Other events, such as push, test everything.
[[ ${EVENT:-} == pull_request || ${EVENT:-} == merge_group || ${EVENT:-} == workflow_dispatch || ${EVENT:-} == schedule ]] ||
  finish all "a '${EVENT:-}' event tests everything"
[[ $head == "$want" ]] || finish all "the checkout $head is not the event's head $want"
[[ ${QUERY:-} != *$'\n'* ]] || finish all 'the query is not one line'
if [[ ${EVENT:-} == workflow_dispatch ]]; then
  dispatch_base=${BASE_SHA:-HEAD^}
  BASE_SHA=$(git rev-parse --verify --end-of-options "${dispatch_base}^{commit}" 2>/dev/null) ||
    finish all "the dispatch base '$dispatch_base' is missing from the checkout (check out with fetch-depth: 0)"
fi
# Resolve the pull request merge's first parent before passing it to the tools.
base=${BASE_SHA:-}
BASE_SHA=$(git rev-parse --verify --end-of-options "${base}^{commit}" 2>/dev/null) ||
  finish all "the base '$base' is missing from the checkout (check out with fetch-depth: 0)"
git -c core.quotePath=false diff -z --raw --no-renames --no-relative --ignore-submodules=none --output="$changed" "$BASE_SHA" "$head" 2>&1 | show >&2 ||
  finish all 'git diff failed'

# Target-determinator hashes the configured graph. Submodule and symlink
# changes can affect files outside the paths in the diff. Changes to shared
# module resolution or Bazel configuration can invalidate the whole graph.
while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
  [[ ${meta:0:15} != *160000* ]] || finish all "the submodule $path changed"
  [[ ${meta:0:15} != *120000* ]] || finish all "the symlink $path changed"
  case ${path##*/} in
  MODULE.bazel* | *.MODULE.bazel | WORKSPACE* | REPO.bazel | \
    .bazelrc* | *bazelrc | .bazelversion | .bazeliskrc | .bazelignore)
    finish all "$path changed"
    ;;
  esac
done <"$changed"

[[ -n ${TD:-} ]] || finish all 'target-determinator is unavailable on this runner'
minutes=${TIMEOUT_MINUTES:-15}
[[ $minutes =~ ^[1-9][0-9]*$ ]] || finish all "timeout-minutes '$minutes' is not a whole number"
# Tests set TIMEOUT_SECONDS to stop a fake run sooner.
seconds=${TIMEOUT_SECONDS:-$((minutes * 60))}

# target-determinator would analyze a change on top of the head as the head.
clean || finish all "the checkout of $head has changes or flagged index entries, or git failed"

read -ra opts <<<"${BAZEL_OPTS:-}"
opts+=(--skip_incompatible_explicit_targets)
# Repository rules run code from the change, so Bazel gets no runner
# command files to write outputs, the summary or the environment through.
isolate=(env -u GITHUB_OUTPUT -u GITHUB_STEP_SUMMARY -u GITHUB_ENV -u GITHUB_PATH -u GITHUB_STATE)
start=$SECONDS ran=1

run_step() {
  step=$1
  step_error=''
  shift
  local left=$((seconds + start - SECONDS)) status=0
  ((left > 0)) || return 124
  deadline "$left" "${isolate[@]}" "$@" 2>"$out/stderr" || status=$?
  cat "$out/stderr" >>"$log" || return
  if ((status != 0)); then
    IFS= read -r step_error <"$out/stderr" || true
  fi
  return "$status"
}

label_sets() {
  jq -Rr 'select(length > 0) | @json' "$1" |
    LC_ALL=C awk -v limit="${2:-0}" '
      chunk != "" && limit && length(chunk) + length($0) + 6 > limit {
        printf "set(%s)\n", chunk
        chunk = ""
      }
      { chunk = (chunk == "" ? $0 : chunk " " $0) }
      END { printf "set(%s)\n", chunk }
    '
}

# Bazel renders list attributes with brackets and a comma-space separator.
# Confirm matches against the actual list, since tags can contain that separator.
manual='(^\[|, )manual(, |\]$)'
manual_tags='any(.attribute[]; .name == "tags" and (.stringListValue | index("manual") != null))'
query_candidates() {
  local scope=$1 excluded_manual candidates
  run_step "$step" bazel query --output=streamed_jsonproto \
    "attr(tags, '$manual', kind('.*_test rule|test_suite rule', $scope))" >"$out/manual.json" || return
  excluded_manual=$(jq -rs "map(.rule | select($manual_tags) | .name | @json) | \"set(\" + join(\" \") + \")\"" \
    "$out/manual.json" 2>>"$log") || return
  # Non-manual suites can still include manual tests. Strict expansion makes
  # invalid suite members fail the query instead of silently dropping them.
  candidates="let suites = kind('test_suite rule', $scope) in
    ((kind('.*_test rule', $scope) except $excluded_manual)
    + tests(\$suites except $excluded_manual))"
  [[ -z ${QUERY:-} ]] || candidates="($candidates) intersect ($QUERY)"
  run_step "$step" bazel query --strict_test_suite --output=label "$candidates" || return
  [[ ${BUILD_TARGETS:-} == true ]] || return 0
  # Building a target builds what it names, so only the targets that no test
  # or other target names need to join.
  run_step "$step" bazel query --output=streamed_jsonproto \
    "kind(rule, $scope) except attr(tags, '$manual', $scope)" >"$out/rules.json" || return
  jq -rs '[.[].rule] | (map(select(.ruleClass | test("_test$|^test_suite$") | not) | .name)
    - map(.ruleInput[]?))[]' "$out/rules.json" 2>>"$log"
}

# bazel_with_candidates: prints a program that runs Bazel with the common
# candidates in place of their stand-in. Linux allows 128 KiB in an argument,
# so the query goes into a file. No target has the stand-in's name, so a query
# that keeps it fails.
stand_in=//:affected-targets-common-candidates
bazel_with_candidates() {
  printf '#!/usr/bin/env bash\nstand_in=%q\n' "$stand_in"
  cat <<'WRAPPER'
set -euo pipefail
dir=${0%/*}
candidates=$(<"$dir/common-set")
args=()
for arg; do
  if [[ $arg == *"$stand_in"* ]]; then
    printf '%s\n' "${arg//"$stand_in"/"$candidates"}" >"$dir/query"
    arg=--query_file=$dir/query
  fi
  args+=("$arg")
done
exec bazel "${args[@]}"
WRAPPER
}

check_base_candidates() {
  local scope=$1
  # One Bazel server reads both commits here, as it does for TD, so it keeps
  # what it loaded. finish restores the head after a failure.
  run_step 'checking out the base' git checkout --quiet --detach "$BASE_SHA" || return
  step='the query of base candidate tests'
  query_candidates "$scope" >"$out/base-candidates" || return
  run_step 'checking out the head' git checkout --quiet --detach "$want" || return

  # An unchanged test may be newly runnable through a suite. Hashing its
  # rule and dependencies at both revisions would miss that change, so each
  # newly runnable test joins the selection itself.
  step='comparing candidate tests'
  LC_ALL=C sort -u -o "$out/base-candidates" "$out/base-candidates" || return
  LC_ALL=C sort -u -o "$out/candidates" "$out/candidates" || return
  LC_ALL=C comm -13 "$out/base-candidates" "$out/candidates" >"$out/new-candidates" || return
  LC_ALL=C comm -12 "$out/base-candidates" "$out/candidates" >"$out/common-candidates" || return
}

select_targets() {
  local scope targets td_output=$out/explanations
  scope="//..."
  # Resolve the wildcard expansion before cquery, which would analyze every
  # matched rule, including intentionally failing manual proof targets.
  step='the query of candidate tests'
  query_candidates "$scope" >"$out/candidates" || return
  if [[ -s $out/candidates ]]; then
    check_base_candidates "$scope" || return
    if [[ -s $out/common-candidates ]]; then
      # Each run of TD analyzes both commits, so one run takes all candidates.
      # They're too long for an argument, so TD gets a stand-in for them. Its
      # own cache must stay off, because the cache's key has only the stand-in.
      step='writing the common candidate tests'
      label_sets "$out/common-candidates" >"$out/common-set" || return
      bazel_with_candidates >"$out/bazel" && chmod +x "$out/bazel" || return
      # TD queries these labels at both revisions, including local overrides.
      run_step target-determinator "$TD" -verbose -bazel "$out/bazel" \
        -nocache_results -delete-cached-worktree -before-query-error-behavior=fatal \
        -targets "$stand_in" "${opts[@]/#/-bazel-opts=}" "$BASE_SHA" >"$td_output" || return
      # Verbose stdout includes optional reasons and can repeat a label for different configurations.
      step='reading target-determinator explanations'
      cat "$td_output" >>"$log" || return
      LC_ALL=C sed 's/ Changes:.*//' "$td_output" | LC_ALL=C sort -u - "$out/new-candidates" >"$file" || return
      selection_reason="target-determinator compared $BASE_SHA with $head"
    else
      step='writing newly runnable tests'
      cat "$out/new-candidates" >"$file" || return
    fi
  fi
  [[ -s $file ]] || return 0
  # Each cquery argument stays under Linux's 128 KiB limit on one argument.
  step='the cquery of manual tags'
  label_sets "$file" 40000 >"$out/tag-chunks" || return
  while IFS= read -r targets; do
    run_step "$step" bazel cquery --output=jsonproto "${opts[@]}" \
      "attr(tags, '$manual', $targets)" >"$out/tags.json" || return
    jq -es "length == 1 and (.[0] | type == \"object\" and ((.results // []) |
      type == \"array\" and all(.[]; .target.rule | ($manual_tags | not))))" "$out/tags.json" >/dev/null 2>>"$log" ||
      finish all 'an affected test is tagged manual, or its tags are unreadable'
  done <"$out/tag-chunks"
}

: >"$file"
: >"$log"
status=0
selection_reason='no candidate tests in common between base and head'
select_targets || status=$?
[[ $status != 0 ]] || finish selected "$selection_reason"
# The log comes from the change too.
tail -n 40 "$log" | show >&2
[[ $status != 124 ]] || finish all "$step timed out after $seconds seconds${step_error:+: $step_error}"
finish all "$step failed with exit status $status${step_error:+: $step_error}"
