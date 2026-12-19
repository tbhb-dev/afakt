#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# Run from the initramfs root. Verify the whole set before inserting anything.
sha256sum -c SHA256SUMS
release=$(uname -r)
test -s SHA256SUMS
while read -r _ archive; do
  name=${archive##*/}
  pack=${name%.cpio.gz}
  dir=$PWD/run/$pack
  mkdir "$dir"
  gzip -dc "$archive" >"$dir/modules.cpio"
  (cd "$dir" && cpio -id <modules.cpio)
  # Each pack carries its own depmod indexes relative to the release directory.
  tree=$dir/root/lib/modules/$release
  mkdir -p "$dir/root/lib/modules"
  mv "$dir/lib/modules/$release/afakt-pack/$pack" "$tree"
  test -s "$tree/list"
  while read -r module; do
    # Nested virtualization may be absent. Only load a supported vendor driver.
    case "$module" in
    kvm_intel) grep -qw vmx proc/cpuinfo || continue ;;
    kvm_amd) grep -qw svm proc/cpuinfo || continue ;;
    esac
    sbin/modprobe -d "$dir/root" "$module"
  done <"$tree/list"
done <SHA256SUMS
echo 1 >proc/sys/kernel/modules_disabled
