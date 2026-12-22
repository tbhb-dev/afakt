#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

inputs=${1:?prepared guest inputs}
supervisor=${2:?signed supervisor}
tests=${3:?worker test binary}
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
  for name in worker_test afakt-workload; do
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

names=(TestContract TestCrash TestRestart TestStaleDisks)
pattern=$(
  IFS='|'
  echo "${names[*]}"
)
AFAKT_VZ_TEST=$dir "$dir/worker_test" -test.v -test.timeout=12m \
  -test.run="^($pattern)\$" >"$dir/test.log" 2>&1 &
status=0
wait "$!" || status=$?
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
