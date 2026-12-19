#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
arch=$1
case "$arch" in
arm64)
  busybox=1.37.0-r21
  hash=cc5be026b4113d670d4355f719b7a0103297a36e59717e45a89d0fbd985af041
  ;;
amd64)
  busybox=1.37.0-r24
  hash=3b80d047f4d70d5f85d834f370b0e4b1bf689ee958c69018a570319b77f49301
  ;;
*) exit 1 ;;
esac
set -- brotli-libs=1.1.1-r0 busybox="$busybox" busybox-binsh="$busybox" \
  c-ares=1.34.9-r0 ca-certificates-bundle=20261020-r0 containerd=2.1.5-r2 \
  containerd-ctr=2.1.5-r2 e2fsprogs=1.47.2-r2 e2fsprogs-libs=1.47.2-r2 \
  git=2.49.1-r0 git-init-template=2.49.1-r0 iproute2=6.15.0-r0 \
  iproute2-minimal=6.15.0-r0 iproute2-ss=6.15.0-r0 iproute2-tc=6.15.0-r0 \
  libblkid=2.41.6-r1 libcap2=2.78-r0 libcom_err=1.47.2-r2 \
  libcrypto3=3.5.10-r0 libcurl=8.14.1-r4 libeconf=0.6.3-r0 \
  libelf=0.193-r0 libexpat=2.11.0-r0 libidn2=2.3.7-r0 \
  libmnl=1.0.5-r2 libpsl=0.21.5-r3 libseccomp=2.6.2-r0 \
  libssl3=3.5.10-r0 libunistring=1.3-r0 libuuid=2.41.6-r1 \
  libxtables=1.8.11-r1 musl=1.2.5-r13 nghttp2-libs=1.69.0-r0 \
  pcre2=10.46-r1 runc=1.3.7-r0 ssl_client="$busybox" \
  zlib=1.4-r0 zstd-libs=1.6.0-r1
if [ "${PRINT_PINS:-}" = 1 ]; then
  printf '%s\n' "$@"
  exit 0
fi
version=6.12.117+deb13-$arch
apk add --no-cache erofs-utils dpkg cpio zstd kmod curl gzip xz
curl -fsSL "https://deb.debian.org/debian/pool/main/l/linux/linux-image-$version-unsigned_6.12.117-1_$arch.deb" -o linux.deb
echo "$hash  linux.deb" | sha256sum -c -
dpkg-deb -x linux.deb linux
ln -s usr/lib linux/lib
depmod -b /linux "$version"
mkdir -p root/etc/apk
cp -R /etc/apk/keys /etc/apk/repositories root/etc/apk/
apk --root /root --no-cache --initdb --no-scripts add "$@"
mkdir -p root/dev root/sys root/proc root/run root/tmp root/work root/var/lib root/root
ln -sf busybox root/bin/sh
for tool in mkdir cat sleep ln rm env id chmod cp mv grep sed tr basename dirname; do ln -sf busybox "root/bin/$tool"; done
ln -sfn /run root/var/run
mkfs.erofs -T0 -zlz4 --all-root /out/base root
if [ "$arch" = arm64 ]; then
  bytes=$(stat -c%s /out/base)
  test "$bytes" -lt 100000000
fi
if [ "$arch" = amd64 ]; then
  apk add --no-cache bash binutils coreutils grep lz4
  curl -fsSL https://raw.githubusercontent.com/torvalds/linux/v6.12/scripts/extract-vmlinux -o extract
  echo "97cfeeeb51de17f4b5928c5442b56e5581314ddef3cedf2523be2049d79394af  extract" | sha256sum -c -
  bash extract "linux/boot/vmlinuz-$version" >/out/kernel
  readelf -h /out/kernel
else
  cp "linux/boot/vmlinuz-$version" /out/kernel
fi
mkdir -p ram/bin ram/sbin ram/lib ram/usr/lib ram/dev ram/proc ram/sys ram/new ram/base ram/scratch
cp /bin/busybox /bin/kmod ram/bin/
ln -s busybox ram/bin/sh
ln -s ../bin/kmod ram/sbin/modprobe
cp -a /lib/*.so* ram/lib/
cp -a /usr/lib/*.so* ram/usr/lib/
for m in virtio_pci virtio_mmio virtio_blk virtio_net virtio_console virtio_rng vmw_vsock_virtio_transport tun ext4 overlay erofs hv_sock hv_storvsc sd_mod; do
  modprobe -d /linux -S "$version" --show-depends "$m" >modules
  while read -r op path _; do
    if [ "$op" = insmod ]; then
      mkdir -p "ram$(dirname "${path#/linux}")"
      cp "$path" "ram${path#/linux}"
    fi
  done <modules
done
cp /linux/lib/modules/"$version"/modules.order /linux/lib/modules/"$version"/modules.builtin* /ram/lib/modules/"$version"/
depmod -b /ram "$version"
cp /input/init ram/init
cp /input/guest ram/guest
chmod 755 ram/init ram/guest
(cd ram && find . >/entries && sort /entries >/sorted && cpio -o -H newc </sorted >/archive && gzip -1c /archive >/out/initrd)
cd /out
wc -c base kernel initrd
printf "%s\n" "$arch" >architecture
sha256sum architecture base kernel initrd >SHA256SUMS
