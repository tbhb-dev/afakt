#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Requires KVM and a static amd64 BusyBox. This exercises the built kernel
# independently of the production-signed vm-base module packs.
if ! busybox=$(command -v busybox); then
  echo 'Firecracker boot test requires busybox on PATH' >&2
  exit 1
fi
if ! headers=$(LC_ALL=C readelf -l -d "$busybox") || grep -Eq 'INTERP|NEEDED' <<<"$headers"; then
  echo 'Firecracker boot test requires a statically linked busybox' >&2
  exit 1
fi
if [[ ! -r /dev/kvm || ! -w /dev/kvm ]]; then
  echo 'Firecracker boot test requires access to /dev/kvm' >&2
  exit 1
fi
kernel=$(realpath "${1:?kernel image}")
work=$(mktemp -d "$TEST_TMPDIR/firecracker.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
cd "$work"

release=v1.19.0
archive=firecracker-$release-x86_64.tgz
curl -fsSL --retry 3 "https://github.com/firecracker-microvm/firecracker/releases/download/$release/$archive" -o "$archive"
echo "400ed33374acad0ab938d0462bfcc4b86a972ea0ae36c8caaab2cf9dc9df5d4a  $archive" | sha256sum -c -
tar -xzf "$archive"
cp "$kernel" kernel
mkdir -p ram/{bin,proc,sys,dev}
cp "$busybox" ram/bin/busybox
ln -s busybox ram/bin/sh
cat >ram/init <<'SH'
#!/bin/sh
set -eu
/bin/busybox mount -t proc proc /proc
/bin/busybox mount -t sysfs sysfs /sys
/bin/busybox zcat /proc/config.gz >/config
for option in ACPI PCI PCI_MMCONFIG PCI_MSI PCIEPORTBUS HOTPLUG_PCI HOTPLUG_PCI_PCIE VIRTIO_PCI; do
  /bin/busybox grep -Fxq "CONFIG_$option=y" /config
done
case "$(/bin/busybox readlink /sys/block/vda)" in
  */pci*) ;;
  *) exit 1 ;;
esac
test -d /sys/bus/pci/slots/1
echo 'Firecracker ACPI/PCI kernel boot passed'
/bin/busybox reboot -f
SH
chmod +x ram/init
(cd ram && find . | cpio --quiet -o -H newc | gzip -n) >initrd
truncate -s 1M disk
cat >config.json <<'JSON'
{
  "boot-source": {"kernel_image_path": "kernel", "initrd_path": "initrd", "boot_args": "console=ttyS0 loglevel=0 reboot=k panic=1"},
  "drives": [{"drive_id": "test", "path_on_host": "disk", "is_root_device": false, "is_read_only": true}],
  "machine-config": {"vcpu_count": 2, "mem_size_mib": 256, "pcie_hotplug_ports": 1}
}
JSON
if ! timeout 30s "release-$release-x86_64/firecracker-$release-x86_64" --enable-pci --no-api --config-file config.json --log-path firecracker.log >console.log 2>&1; then
  cat firecracker.log console.log >&2
  exit 1
fi
if ! grep -Fq 'Firecracker ACPI/PCI kernel boot passed' console.log; then
  cat firecracker.log console.log >&2
  exit 1
fi
echo 'Firecracker ACPI/PCI kernel boot passed'
