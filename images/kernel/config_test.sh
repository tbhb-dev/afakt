#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

target=${1:?target}
shift
required="MODULES MODULE_SIG MODULE_SIG_FORCE MODULE_SIG_SHA512 MODULE_SIG_KEY_TYPE_MLDSA_65
  SECURITY SECURITYFS SECURITY_NETWORK SECURITY_LANDLOCK BPF_LSM CPU_MITIGATIONS
  BPF_SYSCALL BPF_JIT BPF_JIT_ALWAYS_ON BPF_EVENTS DEBUG_INFO_BTF CGROUP_BPF SECCOMP SECCOMP_FILTER
  BLK_DEV_INITRD RD_GZIP DEVTMPFS EXT4_FS EROFS_FS EROFS_FS_ZIP OVERLAY_FS DM_VERITY DM_INIT
  INOTIFY_USER FHANDLE IKCONFIG_PROC TUN DUMMY VSOCKETS IP_MULTIPLE_TABLES IPV6_MULTIPLE_TABLES
  NF_TABLES NF_TABLES_INET NFT_FIB_INET NFT_TPROXY NFT_SOCKET
  CGROUPS NAMESPACES USER_NS PID_NS NET_NS"
modules="FUSE_FS VETH BRIDGE BRIDGE_NETFILTER NF_CONNTRACK NF_NAT NFT_MASQ"
# Off means no =y or =m line: a symbol whose dependencies are unmet is absent from .config.
# No NIC (the guest has no network device), no AF_PACKET or MPTCP (both bypass the capture or
# Landlock rules), no TIOCSTI injection, and no signing key or signature waiver in the build.
absent="MODULE_SIG_ALL PKCS7_WAIVE_AUTHATTRS_REJECTION_FOR_MLDSA MODULE_UNLOAD
  VIRTIO_NET HYPERV_NET PACKET MPTCP LEGACY_TIOCSTI"
case "$target" in
vz-arm64)
  required+=" PCI_HOST_GENERIC VIRTIO_PCI VIRTIO_CONSOLE RTC_DRV_PL031 ARM64_VA_BITS_48"
  modules+=" DRM_VIRTIO_GPU"
  absent+=" VIRTUALIZATION KVM COMPAT"
  ;;
firecracker-amd64)
  required+=" KVM_GUEST VIRTIO_MMIO VIRTIO_MMIO_CMDLINE_DEVICES X86_MPPARSE"
  ;;
hyperv-amd64)
  required+=" HYPERV HYPERV_VMBUS HYPERV_STORAGE BLK_DEV_SD HYPERV_VSOCKETS HYPERV_UTILS"
  absent+=" VIRTIO_VSOCKETS"
  ;;
*) exit 2 ;;
esac
if [[ $target == *-amd64 ]]; then
  required+=" SERIAL_8250_CONSOLE KVM_IOAPIC"
  modules+=" KVM KVM_INTEL KVM_AMD"
  absent+=" IA32_EMULATION"
fi
if [[ $target != hyperv-amd64 ]]; then
  required+=" VIRTIO_BLK HW_RANDOM_VIRTIO VIRTIO_VSOCKETS"
  absent+=" HYPERV HYPERV_VSOCKETS"
fi
{
  for opt in $required; do echo "CONFIG_$opt=y"; done
  for opt in $modules; do echo "CONFIG_$opt=m"; done
  echo 'CONFIG_LSM="landlock,bpf"'
  echo 'CONFIG_MODULE_SIG_KEY=""'
  echo 'CONFIG_SYSTEM_TRUSTED_KEYS="non-production-test.pem"'
} | while read -r line; do
  grep -Fxq "$line" "$@" || {
    echo "$target requires $line" >&2
    exit 1
  }
done
for opt in $absent; do
  ! grep -Eq "^CONFIG_$opt=[ym]$" "$@" || {
    echo "$target must not set CONFIG_$opt" >&2
    exit 1
  }
done
