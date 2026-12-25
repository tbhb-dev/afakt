#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# Run from the initramfs root. Verify the whole set before inserting anything.
test -s SHA256SUMS
sha256sum -c SHA256SUMS
# An omitted option selects all packs. Validate an explicit list before loading any.
wanted=$(sed -n 's/^/ /; s/.* afakt\.packs=\([^ ]*\).*/,\1,/p' proc/cmdline)
if [ -n "$wanted" ] && [ "$wanted" != ,none, ]; then
  archives=$(sed 's/^[^ ]*  //' SHA256SUMS)
  remaining=${wanted#,}
  while [ -n "$remaining" ]; do
    pack=${remaining%%,*}
    remaining=${remaining#*,}
    # FUSE is built in. Part two removes this name when it pins the new image.
    [ "$pack" != fuse ] || continue
    if [ "$pack" = none ] || ! printf '%s\n' "$archives" | grep -Fqx "packs/$pack.cpio.gz"; then
      echo "invalid module pack: $pack" >&2
      exit 1
    fi
  done
fi
release=$(uname -r)
while [ "$wanted" != ,none, ] && read -r _ archive; do
  name=${archive##*/}
  pack=${name%.cpio.gz}
  case "${wanted:-,$pack,}" in
  *",$pack,"*) ;;
  *) continue ;;
  esac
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
