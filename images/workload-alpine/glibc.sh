#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Pack glibc's loader and six core libraries from an Ubuntu OCI layout so that
# glibc-only agent binaries start on Alpine: glibc.sh JQ ROOTFS_SH OUT ARCH LAYOUT.
set -euo pipefail
umask 022
jq=$1 rootfs=$2 out=$3 arch=$4 layout=$5
case $arch in
amd64)
  libdir=usr/lib/x86_64-linux-gnu
  loader=ld-linux-x86-64.so.2
  linkdir=lib64
  ;;
arm64_v8)
  libdir=usr/lib/aarch64-linux-gnu
  loader=ld-linux-aarch64.so.1
  linkdir=lib
  ;;
*)
  echo "glibc.sh: unsupported arch $arch" >&2
  exit 2
  ;;
esac

work=$(mktemp -d "${TMPDIR:-/tmp}/glibc.XXXXXX")
trap 'rm -rf "$work"' EXIT
root=$work/root stage=$work/stage
"$rootfs" "$jq" "$layout" "$root"

files=(
  "$loader"
  libc.so.6
  libm.so.6
  libdl.so.2
  librt.so.1
  libpthread.so.0
  libresolv.so.2
)

mkdir -p "$stage/$libdir" "$stage/$linkdir"
for file in "${files[@]}"; do
  cp -L --preserve=mode "$root/$libdir/$file" "$stage/$libdir/$file"
done
ln -s "/$libdir/$loader" "$stage/$linkdir/$loader"

# Alpine's /lib is a real directory; leave it out so the layer doesn't replace
# it or change its mode.
{
  printf './%s\n' "$libdir"
  for file in "${files[@]}"; do
    printf './%s/%s\n' "$libdir" "$file"
  done
  if [[ $linkdir != lib ]]; then
    printf './%s\n' "$linkdir"
  fi
  printf './%s/%s\n' "$linkdir" "$loader"
} | LC_ALL=C sort >"$work/entries"

tar --numeric-owner --owner=0 --group=0 --mtime=@0 --format=gnu --no-recursion \
  -C "$stage" -cf "$work/layer.tar" --verbatim-files-from -T "$work/entries"
gzip -9nc "$work/layer.tar" >"$out"
