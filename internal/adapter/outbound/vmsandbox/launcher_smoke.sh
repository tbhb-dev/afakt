#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Boot a guest under the launcher with a real Cloud Hypervisor, by hand.
# A missing tool or input fails the test.
set -euo pipefail

launcher=$PWD/$1
: "${CLOUD_HYPERVISOR:?set it to a static cloud-hypervisor executable}"
: "${CH_KERNEL:?set it to a guest kernel that Cloud Hypervisor can boot}"
for tool in /usr/bin/bwrap curl pgrep; do
  command -v "$tool" >/dev/null || {
    echo "missing tool: $tool" >&2
    exit 1
  }
done
[[ -r /dev/kvm && -w /dev/kvm ]] || {
  echo "/dev/kvm is not usable" >&2
  exit 1
}

work=$(mktemp -d /tmp/afakt-smoke.XXXXXX)
pid=
trap '[[ -z $pid ]] || kill "$pid" 2>/dev/null || true; rm -rf "$work"' EXIT
mkdir "$work/images" "$work/disks" "$work/sockets"
cp "$CH_KERNEL" "$work/images/kernel"
truncate -s 16M "$work/disks/root.raw"
echo secret >"$work/secret"

api() {
  curl --silent --show-error --fail-with-body --max-time 10 \
    --unix-socket "$work/sockets/api.sock" "http://localhost/api/v1/$1" "${@:2}"
}

# Descriptor 9 and the variable must not reach the hypervisor.
AFAKT_SMOKE=leak "$launcher" launch-hypervisor \
  "$CLOUD_HYPERVISOR" "$work/images" "$work/disks" "$work/sockets" \
  --api-socket /sockets/api.sock 9<"$work/secret" </dev/null >"$work/console" 2>&1 &
pid=$!

for _ in {1..50}; do
  api vmm.ping >/dev/null 2>&1 && break
  sleep 0.2
done
ping=$(api vmm.ping) || {
  cat "$work/console" >&2
  exit 1
}
echo "ping: $ping"

# bubblewrap stays outside, with its init and then the hypervisor below it.
init=$(pgrep -P "$pid")
hypervisor=$(pgrep -P "$init")
grep -E '^(NoNewPrivs|Seccomp|CapEff):' "/proc/$hypervisor/status"
grep -qx $'NoNewPrivs:\t1' "/proc/$hypervisor/status"
grep -qx $'Seccomp:\t2' "/proc/$hypervisor/status"
environment=$(tr '\0' '\n' <"/proc/$hypervisor/environ")
[[ -z $environment ]] || {
  echo "environment reached the hypervisor" >&2
  exit 1
}
descriptors=$(ls -l "/proc/$hypervisor/fd")
[[ $descriptors != *secret* ]] || {
  echo "descriptor reached the hypervisor" >&2
  exit 1
}

api vm.create -X PUT -H 'Content-Type: application/json' -d '{
  "payload": {"kernel": "/images/kernel", "cmdline": "console=ttyS0"},
  "disks": [{"path": "/disks/root.raw", "image_type": "Raw"}],
  "serial": {"mode": "Tty"}, "console": {"mode": "Off"}}'
api vm.boot -X PUT
for _ in {1..100}; do
  grep -q '\[vda\]' "$work/console" && break
  sleep 0.2
done
grep -m1 'Linux version' "$work/console"
grep -m1 '\[vda\]' "$work/console" || {
  cat "$work/console" >&2
  exit 1
}
api vm.pause -X PUT
api vm.resume -X PUT
api vmm.shutdown -X PUT
wait "$pid"
pid=
ls "$work/sockets"
echo PASS
