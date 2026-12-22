#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

inputs=${1:?prepared guest inputs}
supervisor=${2:?signed supervisor}
tests=${3:?worker test binary}
# Unix sockets have a 104-byte path limit on macOS. Keep the state root short.
dir=$(mktemp -d /tmp/vz-supervisor.XXXXXX)

cleanup() {
  # TestRestart starts a second test process and deliberately leaves a
  # supervisor running across its exit. Stop both before deleting the assets.
  # Match the executable paths in this private directory only.
  for name in worker_test afakt-workload; do
    while :; do
      pids=$(ps -axww -o pid= -o command= | awk -v path="$dir/$name" '$2 == path {print $1}')
      [[ -n $pids ]] || break
      while read -r pid; do
        kill -KILL "$pid" 2>/dev/null || true
      done <<<"$pids"
      sleep 0.1
    done
  done
  rm -rf "$dir"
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

AFAKT_VZ_TEST=$dir "$dir/worker_test" -test.v -test.timeout=12m \
  -test.run='^(TestContract|TestCrash|TestRestart|TestStaleDisks)$' &
wait "$!"
