#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Run the boot test of the Mac VM driver. Fill the inputs folder as vz.yml does,
# and build the test with
# `built.sh //internal/adapter/outbound/vz/boottest:boottest_test`.
set -euo pipefail

inputs=${1:?prepared guest inputs}
test_binary=${2:?driver boot test binary}
plist=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/vz.plist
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
cp "$test_binary" "$dir/driver_test"
chmod u+w "$dir/driver_test"
/usr/bin/codesign -f -s - --entitlements "$plist" "$dir/driver_test"

# In the background, so that a signal reaches the traps at once.
TMPDIR=$dir AFAKT_VZ_TEST=$dir "$dir/driver_test" -test.v -test.timeout=5m &
wait "$!"
