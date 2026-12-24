#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

inputs=${1:?prepared guest inputs}
supervisor=${2:?signed supervisor}
tests=${3:?worker test binary}
local_tests=${4:?local workload test binary}
cli=${5:?afakt command-line tool}
# Go runs a test from its package directory. TestRepeatedDial builds its guest
# helper from a path below that one, with the `go` on PATH.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# Unix sockets have a 104-byte path limit on macOS. Keep the state root short.
dir=$(mktemp -d /tmp/vz-supervisor.XXXXXX)

# Print the PIDs of the processes that run one executable of this directory.
running() {
  ps -axww -o pid= -o command= | awk -v path="$dir/$1" '$2 == path {print $1}'
}

cleanup() {
  # TestRestart starts a second test process and deliberately leaves a
  # supervisor running across its exit. Stop both before deleting the assets.
  # Match the executable paths in this private directory only.
  local name pids pid attempt status=$?
  for name in worker_test afakt afakt-workload bin/localworkload_test bin/afakt-workload; do
    for ((attempt = 0; attempt < 50; attempt++)); do
      pids=$(running "$name")
      [[ -n $pids ]] || break
      while read -r pid; do
        kill -KILL "$pid" 2>/dev/null || true
      done <<<"$pids"
      sleep 0.1
    done
    pids=$(running "$name")
    if [[ -n $pids ]]; then
      echo "cannot stop $name: PID ${pids//$'\n'/ }" >&2
      status=1
    fi
  done
  # A file, not a pipe: a surviving supervisor inherits stderr and would hold a
  # pipe open. Print it here so an interrupted run shows it too.
  cat "$dir/test.log" 2>/dev/null || true
  rm -rf "$dir"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

tar -C "$dir" -xf "$inputs/arm64.tar"
(cd "$dir" && shasum -a 256 -c SHA256SUMS)
cp "$inputs/workspace.ext4" "$dir/workspace.ext4"
cp -R "$inputs/oci" "$dir/oci"
mkfile -n 2g "$dir/scratch"
# crane writes the selected platform manifest into the OCI layout index.
digest=$(jq -er '.manifests | select(length == 1) | .[0].digest' "$dir/oci/index.json")
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
test -f "$dir/oci/blobs/sha256/${digest#sha256:}"
printf '%s\n' "$digest" >"$dir/digest"
cp "$supervisor" "$dir/afakt-workload"
codesign --verify --strict "$dir/afakt-workload"
cp "$tests" "$dir/worker_test"
# The local workload tests write the supervisor beside their own executable and
# remove it afterward, so they need a directory apart from the one above.
mkdir "$dir/bin"
cp "$local_tests" "$dir/bin/localworkload_test"
cp "$cli" "$dir/afakt"

status=0

# Run a command in a new workload with the command-line tool, and compare its
# exit status, output and errors. The tool finds the supervisor beside itself,
# and the digest file makes it use the images in this folder.
workload() {
  local got=0 out err
  AFAKT_STORAGE_ASSETS=$dir "$dir/afakt" workload run --local --rm -- sh -c "$1" \
    </dev/null >"$dir/out" 2>"$dir/err" &
  wait "$!" || got=$?
  out=$(<"$dir/out")
  err=$(<"$dir/err")
  if [[ $got != "$2" || $out != "$3" || $err != "$4" ]]; then
    printf 'afakt workload run "%s": status %s, output "%s", errors "%s"\n' \
      "$1" "$got" "$out" "$err" >&2
    status=1
    return
  fi
  echo "afakt workload run \"$1\": status $got"
}
workload 'id -u' 0 1000 ''
workload 'echo hi; echo err >&2; exit 7' 7 hi err
# --rm deletes the workload and ends its supervisor, which can take a moment.
for ((attempt = 0; attempt < 50; attempt++)); do
  left=$(ls -A "$dir/local" || true)
  left+=$(running afakt-workload)
  [[ -n $left ]] || break
  sleep 0.1
done
if [[ -n $left ]]; then
  echo "afakt workload run --rm left $left" >&2
  status=1
fi

# Run the named tests of one binary from its package directory.
run() {
  local package=$1 binary=$2 pattern
  shift 2
  names+=("$@")
  pattern=$(
    IFS='|'
    echo "$*"
  )
  (cd "$root/$package" && AFAKT_VZ_TEST=$dir exec "$binary" -test.v \
    -test.timeout=8m -test.run="^($pattern)\$") >>"$dir/test.log" 2>&1 &
  wait "$!" || status=$?
}

names=()
run internal/bootstrap/worker/boottest "$dir/worker_test" TestContract TestCrash \
  TestRestart TestStaleDisks TestKeylessKill TestRepeatedDial
run internal/bootstrap/localworkload "$dir/bin/localworkload_test" TestLocalControlKey \
  TestPinnedImage
# Show the log ahead of the verdicts below, and keep cleanup from repeating it.
cat "$dir/test.log"
mv "$dir/test.log" "$dir/done.log"

# `go test` exits 0 after a skip, or when a name matches no test.
if grep -q -e '--- SKIP:' "$dir/done.log"; then
  echo 'a supervisor test was skipped' >&2
  status=1
fi
for name in "${names[@]}"; do
  if ! grep -q -e "^--- PASS: $name " "$dir/done.log"; then
    echo "$name did not pass" >&2
    status=1
  fi
done
((status == 0))
