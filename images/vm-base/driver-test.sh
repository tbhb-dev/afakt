#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Run the boot test of the Mac VM driver, and the new tree's boot tests. Fill the
# inputs folder as vz.yml does, and build the tests, the helper for the guest and
# the new tree's programs as that does, with built.sh.
set -euo pipefail

inputs=${1:?prepared guest inputs}
test_binary=${2:?driver boot test binary}
helper=${3:?dial helper for the guest}
next_test=${4:?boot test binary of the new tree}
export AFAKT_SUPERVISOR=${5:?signed supervisor} AFAKT_PROXY=${6:?workload proxy}
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
dir=$(mktemp -d /tmp/vz-driver.XXXXXX)
dir=$(cd "$dir" && pwd -P)

# Print the PIDs of the test and of each process with a file of this folder open,
# which includes the process that macOS runs a VM in.
left() {
  ps -axww -o pid= -o command= | awk -v path="$dir/driver_test" '$2 == path {print $1}'
  /usr/sbin/lsof -t +D "$dir" 2>/dev/null || true
}

cleanup() {
  local pids pid attempt status=$?
  # macOS ends a VM's process by itself when its client dies. Give it 5 seconds.
  for ((attempt = 0; attempt < 50; attempt++)); do
    pids=$(left)
    [[ -n $pids ]] || break
    while read -r pid; do
      if ((attempt == 0 || attempt > 40)); then kill -KILL "$pid" 2>/dev/null || true; fi
    done <<<"$pids"
    sleep 0.1
  done
  pids=$(left)
  if [[ -n $pids ]]; then
    echo "cannot stop PID ${pids//$'\n'/ }" >&2
    status=1
  fi
  # An interrupted run shows its log too.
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
cp "$helper" "$dir/dial"
cp "$test_binary" "$dir/driver_test"
chmod u+w "$dir/driver_test"
/usr/bin/codesign -f -s - --entitlements "$root/images/vm-base/vz.plist" "$dir/driver_test"

# Run every test of a binary from its package directory, and require the named ones
# to pass: `go test` exits 0 after a skip, or without a test that's gone. The
# security pages can only name a test as one with a real guest if it's here.
run() {
  local package=$1 binary=$2 name status=0
  shift 2
  # In the background, so that a signal reaches the traps at once.
  (cd "$root/$package" && TMPDIR=$dir AFAKT_VZ_TEST=$dir exec "$binary" -test.v \
    -test.timeout=5m -test.parallel=4) >"$dir/test.log" 2>&1 &
  wait "$!" || status=$?
  # Show the log ahead of the verdicts below, and keep cleanup from repeating it.
  cat "$dir/test.log"
  mv "$dir/test.log" "$dir/done.log"
  if grep -q -e '--- SKIP:' "$dir/done.log"; then
    echo 'a driver test was skipped' >&2
    status=1
  fi
  for name in "$@"; do
    if ! grep -q -e "^--- PASS: $name " "$dir/done.log"; then
      echo "$name did not pass" >&2
      status=1
    fi
  done
  return "$status"
}

# A failure of one tree's tests must not hide what the other's find.
status=0
run internal/adapter/outbound/vz/boottest "$dir/driver_test" TestBoot TestTerminal TestAttach \
  TestFourAtOnce TestScratchWithData TestFailedVM TestBootKey TestStray TestSlowReader || status=1
# This one fetches its own guest, and signs a copy of itself to start VMs.
run internal/modules/workloads/internal/osdrivers/macos/vz/boottest "$next_test" \
  TestBoot TestSandboxedSupervisor TestSupervisorCrash || status=1
((status == 0))
