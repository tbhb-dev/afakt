#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs fetch-retry.sh with stand-ins for bazel and sleep.
set -euo pipefail

script=$PWD/.github/fetch-retry.sh
bin=$TEST_TMPDIR/bin
log=$TEST_TMPDIR/calls.log
count=$TEST_TMPDIR/count
mkdir -p "$bin"
export PATH=$bin:$PATH

cat >"$bin/bazel" <<'EOF'
#!/usr/bin/env bash
printf 'bazel' >>"${CALL_LOG:?}"
for arg; do
  printf ' <%s>' "$arg" >>"$CALL_LOG"
done
printf '\n' >>"$CALL_LOG"
n=0
if [[ -f ${COUNT_FILE:?} ]]; then
  n=$(<"$COUNT_FILE")
fi
n=$((n + 1))
echo "$n" >"$COUNT_FILE"
if ((n <= FAIL_COUNT)); then
  echo "simulated fetch failure #$n" >&2
  exit "${FAIL_EXIT:-1}"
fi
EOF
cat >"$bin/sleep" <<'EOF'
#!/usr/bin/env bash
printf 'sleep <%s>\n' "$1" >>"${CALL_LOG:?}"
EOF
chmod +x "$bin/bazel" "$bin/sleep"

fail() {
  echo "$1" >&2
  exit 1
}

run_case() {
  local name=$1 want_status=$2 fail_count=$3 fail_exit=${4:-1}
  shift 4 || true
  : >"$log"
  rm -f "$count"
  local status=0 out
  out=$(CALL_LOG=$log COUNT_FILE=$count FAIL_COUNT=$fail_count FAIL_EXIT=$fail_exit \
    "$script" --config=ci '//a:target' 'arg with spaces' 2>&1) || status=$?
  [[ $status -eq $want_status ]] || fail "$name: expected exit $want_status, got $status"

  local want_calls=$((fail_count + 1))
  if ((want_calls > 3)); then want_calls=3; fi
  local want_sleeps=$((want_calls - 1))
  local got_bazel got_sleep
  got_bazel=$(grep -c '^bazel ' "$log" || true)
  got_sleep=$(grep -c '^sleep <30>$' "$log" || true)
  [[ $got_bazel -eq $want_calls ]] || fail "$name: expected $want_calls bazel calls, got $got_bazel"
  [[ $got_sleep -eq $want_sleeps ]] || fail "$name: expected $want_sleeps sleep 30 calls, got $got_sleep"
  grep -Fxq 'bazel <build> <--nobuild> <--config=ci> <//a:target> <arg with spaces>' "$log" || {
    local calls
    calls=$(<"$log")
    fail "$name: unexpected bazel arguments: $calls"
  }
  if ((fail_count >= 3)); then
    [[ $out == *"simulated fetch failure #3"* ]] || fail "$name: missing final bazel error in output: $out"
  fi
}

run_case "succeeds immediately" 0 0
run_case "fails once" 0 1
run_case "fails twice" 0 2
run_case "fails every time" 42 5 42

# A startup option goes before the command.
: >"$log"
rm -f "$count"
CALL_LOG=$log COUNT_FILE=$count FAIL_COUNT=1 "$script" --output_base=/second //a:target 2>/dev/null ||
  fail "startup option: expected success"
got=$(grep -Fxc 'bazel <--output_base=/second> <build> <--nobuild> <//a:target>' "$log" || true)
[[ $got -eq 2 ]] || fail "startup option: expected 2 calls with it first, got $got"

: >"$log"
rm -f "$count"
status=0
CALL_LOG=$log COUNT_FILE=$count FAIL_COUNT=0 "$script" 2>/dev/null || status=$?
[[ $status -ne 0 ]] || fail "no arguments: expected non-zero exit"
[[ ! -s $log ]] || fail "no arguments: expected no bazel calls"
