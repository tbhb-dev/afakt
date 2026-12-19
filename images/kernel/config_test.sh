#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

target=${1:?target}
shift
required="MODULES MODULE_SIG MODULE_SIG_FORCE MODULE_SIG_KEY_TYPE_MLDSA_65
  SECURITY SECURITYFS SECURITY_LANDLOCK SECURITY_YAMA SECURITY_APPARMOR
  BPF_SYSCALL BPF_JIT BPF_EVENTS BPF_LSM DEBUG_INFO_BTF SECCOMP_FILTER
  BLK_DEV_INITRD RD_GZIP DEVTMPFS EXT4_FS EROFS_FS OVERLAY_FS TUN VSOCKETS
  CGROUPS CGROUP_BPF NAMESPACES USER_NS PID_NS NET_NS"
modules="FUSE_FS VETH BRIDGE BRIDGE_NETFILTER NF_CONNTRACK NF_NAT NF_TABLES NFT_MASQ"
case "$target" in
vz-arm64)
  required+=" PCI_HOST_GENERIC VIRTIO_PCI SERIAL_AMBA_PL011_CONSOLE"
  modules+=" DRM_VIRTIO_GPU"
  ;;
firecracker-amd64) required+=" KVM_GUEST VIRTIO_MMIO VIRTIO_MMIO_CMDLINE_DEVICES SERIAL_8250_CONSOLE" ;;
hyperv-amd64) required+=" HYPERV HYPERV_VMBUS HYPERV_STORAGE BLK_DEV_SD HYPERV_NET HYPERV_VSOCKETS" ;;
*) exit 2 ;;
esac
if [[ $target != hyperv-amd64 ]]; then
  required+=" VIRTIO_BLK VIRTIO_NET VIRTIO_CONSOLE HW_RANDOM_VIRTIO VIRTIO_VSOCKETS"
fi
{
  for opt in $required; do echo "CONFIG_$opt=y"; done
  for opt in $modules; do echo "CONFIG_$opt=m"; done
  echo 'CONFIG_LSM="landlock,yama,apparmor,bpf"'
  echo 'CONFIG_MODULE_SIG_KEY=""'
  echo 'CONFIG_SYSTEM_TRUSTED_KEYS="non-production-test.pem"'
  echo '# CONFIG_MODULE_SIG_ALL is not set'
} | while read -r line; do
  grep -Fxq "$line" "$@" || {
    echo "$target requires $line" >&2; exit 1
  }
done
