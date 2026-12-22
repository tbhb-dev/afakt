#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Boots the kernel under Cloud Hypervisor and Firecracker. Needs /dev/kvm, curl
# and a static amd64 BusyBox. It exercises the built kernel independently of
# the production-signed vm-base module packs, and fails rather than skips.
if ! busybox=$(command -v busybox); then
  echo 'Boot test requires busybox on PATH' >&2
  exit 1
fi
if ! headers=$(LC_ALL=C readelf -l -d "$busybox") || grep -Eq 'INTERP|NEEDED' <<<"$headers"; then
  echo 'Boot test requires a statically linked busybox' >&2
  exit 1
fi
if [[ ! -r /dev/kvm || ! -w /dev/kvm ]]; then
  echo 'Boot test requires access to /dev/kvm' >&2
  exit 1
fi
kernel=$(realpath "${1:?kernel image}")
probe=$(realpath "${2:?guest probe}")
work=$(mktemp -d "${TEST_TMPDIR:-${TMPDIR:-/tmp}}/boot.XXXXXXXX")
listener=
cleanup() {
  [[ -z $listener ]] || kill "$listener" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT
cd "$work"

fetch() { # url sha256 file
  curl -fsSL --retry 3 "$1" -o "$3"
  echo "$2  $3" | sha256sum -c -
}
fc=v1.19.0
ch=v55.0
fetch "https://github.com/firecracker-microvm/firecracker/releases/download/$fc/firecracker-$fc-x86_64.tgz" \
  400ed33374acad0ab938d0462bfcc4b86a972ea0ae36c8caaab2cf9dc9df5d4a firecracker.tgz
fetch "https://github.com/cloud-hypervisor/cloud-hypervisor/releases/download/$ch/cloud-hypervisor-static" \
  ce7133bf535ed5a4e2a63ea1f26025445a5b1241f73ddfb81ff2fbcb2e803a59 cloud-hypervisor
fetch "https://github.com/cloud-hypervisor/cloud-hypervisor/releases/download/$ch/ch-remote-static" \
  2a77651c6a628a5a0edf9ec07b79a2996104577662489ec670ae65511f17ba69 ch-remote
chmod +x cloud-hypervisor ch-remote
tar -xzf firecracker.tgz
firecracker=release-$fc-x86_64/firecracker-$fc-x86_64
cp "$kernel" kernel
cp "$probe" guestprobe

# The guest checks its kernel, calls the host and reads disks as they come and
# go. The command line picks how it stops.
mkdir -p ram/{bin,proc,sys,dev}
cp "$busybox" ram/bin/busybox
cp guestprobe ram/bin/guestprobe
ln -s busybox ram/bin/sh
cat >ram/init <<'SH'
#!/bin/sh
set -eu
b=/bin/busybox
$b mount -t proc proc /proc
$b mount -t sysfs sysfs /sys
$b mount -t devtmpfs devtmpfs /dev
$b zcat /proc/config.gz >/config
for option in ACPI PCI PCI_MMCONFIG PCI_MSI PCIEPORTBUS HOTPLUG_PCI HOTPLUG_PCI_PCIE HOTPLUG_PCI_ACPI PVH VIRTIO_PCI; do
  $b grep -Fxq "CONFIG_$option=y" /config
done
case "$($b readlink /sys/block/vda)" in
  */pci*) ;;
  *) exit 1 ;;
esac
# Firecracker reserves a PCI Express root port, which registers a hot-plug slot.
if $b grep -q 'slot=1' /proc/cmdline; then test -d /sys/bus/pci/slots/1; fi
echo "serial:$($b cat /sys/block/vda/serial 2>/dev/null || true)"
# Reports the Landlock version, then calls the host over vsock.
/bin/guestprobe guest 1024
echo 'ready'
if $b grep -q 'hotplug=1' /proc/cmdline; then
  until [ -b /dev/vdb ]; do $b sleep 0.1; done
  echo "hotserial:$($b cat /sys/block/vdb/serial 2>/dev/null || true)"
  echo "hotplug:$($b dd if=/dev/vdb bs=14 count=1 2>/dev/null)"
  while [ -b /dev/vdb ]; do $b sleep 0.1; done
  echo 'removed'
fi
$b sync
if $b grep -q 'stop=reboot' /proc/cmdline; then $b reboot -f; else $b poweroff -f; fi
$b sleep 30
SH
chmod +x ram/init
(cd ram && find . | cpio --quiet -o -H newc | gzip -n) >initrd
truncate -s 1M disk
truncate -s 1M hot
printf 'afakt-hotplug\n' | dd of=hot conv=notrunc 2>/dev/null

wait_for() { # file text seconds
  for _ in $(seq $(($3 * 10))); do
    grep -Fq "$2" "$1" && return 0
    sleep 0.1
  done
  echo "Timed out waiting for '$2'" >&2
  return 1
}
fail() {
  kill "${pid:-}" 2>/dev/null || true
  cat "$@" >&2
  exit 1
}
# Listens where the hypervisor forwards the guest's connection to port 1024.
listen() { # vsock socket
  ./guestprobe host "$1_1024" >host.log 2>&1 &
  listener=$!
  for _ in {1..50}; do
    [[ -S $1_1024 ]] && return 0
    sleep 0.1
  done
  fail host.log
}
check_guest() { # name log
  grep -E 'landlock: guest ABI [0-9]+, launcher needs [0-9]+' console.log || fail console.log "$2"
  wait "$listener" || fail console.log host.log "$2"
  listener=
  grep -Fx 'vsock: received "call from the guest\n"' host.log || fail host.log
  grep -F 'vsock: received "answer from the host\n"' console.log || fail console.log
}
# A panic also resets the guest, so the exit status alone proves nothing.
finish() { # name kernel's last words
  status=0
  wait "$pid" || status=$?
  [[ $status -eq 0 ]] || {
    echo "$1 exited with status $status" >&2
    fail console.log
  }
  if grep -Fq 'Kernel panic' console.log || ! grep -F "reboot: $2" console.log; then
    fail console.log
  fi
  echo "$1 boot passed"
}

# Cloud Hypervisor: read the serial, call the host, hotplug a disk, remove it
# and power off. A second boot ends in a reboot. Either way it must exit.
cloud() { # command line
  rm -f api.sock ch.vsock
  : >console.log
  timeout 60s ./cloud-hypervisor --kernel kernel --initramfs initrd --cpus boot=2 --memory size=256M \
    --disk "path=disk,readonly=on,image_type=raw,serial=afakt-disk" --serial file=console.log --console off \
    --vsock cid=3,socket=ch.vsock --api-socket path=api.sock --guest-reset-action exit-vmm \
    --cmdline "console=ttyS0 loglevel=1 panic=1 $1" >cloud-hypervisor.log 2>&1 &
  pid=$!
}
listen ch.vsock
cloud 'stop=poweroff hotplug=1'
wait_for console.log 'ready' 30 || fail console.log cloud-hypervisor.log
check_guest 'Cloud Hypervisor' cloud-hypervisor.log
# The serial console ends lines with a carriage return.
grep -Ex $'serial:afakt-disk\r?' console.log || fail console.log
./ch-remote --api-socket api.sock add-disk path=hot,image_type=raw,id=hot0,serial=hot-disk >/dev/null || fail cloud-hypervisor.log
wait_for console.log 'hotplug:' 30 || fail console.log cloud-hypervisor.log
grep -Ex $'hotserial:hot-disk\r?' console.log || fail console.log
grep -Ex $'hotplug:afakt-hotplug\r?' console.log || fail console.log
./ch-remote --api-socket api.sock remove-device hot0 || fail cloud-hypervisor.log
wait_for console.log 'removed' 30 || fail console.log cloud-hypervisor.log
finish 'Cloud Hypervisor poweroff' 'Power down'

listen ch.vsock
cloud 'stop=reboot'
wait_for console.log 'ready' 30 || fail console.log cloud-hypervisor.log
check_guest 'Cloud Hypervisor' cloud-hypervisor.log
finish 'Cloud Hypervisor reboot' 'Restarting system'

# Firecracker: see the hot-plug slot, call the host, hot-add a disk, remove it
# and stop. Its only exit is a keyboard reset.
cat >config.json <<'JSON'
{
  "boot-source": {"kernel_image_path": "kernel", "initrd_path": "initrd", "boot_args": "console=ttyS0 loglevel=1 reboot=k panic=1 stop=reboot slot=1 hotplug=1"},
  "drives": [{"drive_id": "test", "path_on_host": "disk", "is_root_device": false, "is_read_only": true}],
  "machine-config": {"vcpu_count": 2, "mem_size_mib": 256, "pcie_hotplug_ports": 1},
  "vsock": {"guest_cid": 3, "uds_path": "fc.vsock"}
}
JSON
listen fc.vsock
: >console.log
timeout 60s "$firecracker" --enable-pci --api-sock fc.sock --config-file config.json --log-path firecracker.log >console.log 2>&1 &
pid=$!
api() { # method path body
  curl -fsS --max-time 10 --unix-socket fc.sock -X "$1" "http://localhost$2" ${3:+-d "$3"}
}
wait_for console.log 'ready' 30 || fail console.log firecracker.log
check_guest Firecracker firecracker.log
api PUT /drives/hot0 '{"drive_id": "hot0", "path_on_host": "hot", "is_root_device": false, "is_read_only": true}' || fail firecracker.log
wait_for console.log 'hotplug:afakt-hotplug' 30 || fail console.log firecracker.log
api DELETE /drives/hot0 || fail firecracker.log
wait_for console.log 'removed' 30 || fail console.log firecracker.log
finish Firecracker 'Restarting system'
