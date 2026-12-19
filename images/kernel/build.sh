#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Linux with LLVM, pahole, OpenSSL >= 3.5 and the usual Kbuild dependencies.
out=$PWD/${1:?output directory}
tarball=$2
cert=$3
check=$4
target=$5
shift 5
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export LC_ALL=C TZ=UTC SOURCE_DATE_EPOCH=0
export KBUILD_BUILD_TIMESTAMP="1970-01-01 00:00:00 UTC" KBUILD_BUILD_VERSION=1
export KBUILD_BUILD_USER=afakt KBUILD_BUILD_HOST=afakt LLVM=1
export KCFLAGS="-fdebug-prefix-map=$work=." KAFLAGS="-fdebug-prefix-map=$work=."
case "$target" in
vz-arm64)
  export ARCH=arm64
  image=Image
  kernel=arch/arm64/boot/Image
  ;;
firecracker-amd64)
  export ARCH=x86_64
  image=vmlinux
  kernel=vmlinux
  ;;
hyperv-amd64)
  export ARCH=x86_64
  image=bzImage
  kernel=arch/x86/boot/bzImage
  ;;
*) exit 2 ;;
esac

tar -xf "$tarball" -C "$work" --strip-components=1
cp "$cert" "$work/non-production-test.pem"
cat "$@" >"$work/spec"
make -s -C "$work" KCONFIG_ALLCONFIG=spec allnoconfig
bash "$check" "$target" "$work/.config"
grep -hE '^(CONFIG_|# CONFIG_)' "$@" >"$work/required"
while read -r option; do
  grep -Fxq "$option" "$work/.config" || {
    echo "Kconfig dropped $option" >&2; exit 1
  }
done <"$work/required"

jobs=$(nproc)
make -s -C "$work" -j"$jobs" "$image" modules
openssl x509 -in "$cert" -outform DER | cmp - "$work/certs/x509_certificate_list"
mkdir -p "$out"
cp "$work/$kernel" "$out/kernel"
cd "$work"
while read -r object; do
  module=${object%.o}.ko
  case "$module" in
  fs/fuse/*) pack=fuse ;;
  drivers/gpu/* | drivers/i2c/* | drivers/virtio/virtio_dma_buf.ko) pack=gpu-virtio ;;
  net/* | drivers/net/*) pack=docker ;;
  *)
    echo "Unassigned module $module" >&2; exit 1
    ;;
  esac
  llvm-strip --strip-debug "$module"
  chmod 644 "$module"
  touch -d @0 "$module"
  echo "$module" >>"$pack.list"
done <modules.order
for list in docker.list fuse.list gpu-virtio.list; do
  if [[ $list == gpu-virtio.list && $target != vz-arm64 ]]; then continue; fi
  test -s "$list"
  sort "$list" | cpio --quiet -o -H newc --owner=0:0 --reproducible |
    gzip -n >"$out/${list%.list}.cpio.gz"
done
