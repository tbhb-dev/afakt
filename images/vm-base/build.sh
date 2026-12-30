#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
arch=$1
runc_version=${2:-}
containerd_version=${3:-}
case "$arch" in
amd64 | arm64) ;;
*) exit 1 ;;
esac
busybox=1.37.0-r24
set -- brotli-libs=1.1.1-r0 busybox="$busybox" busybox-binsh="$busybox" \
  c-ares=1.34.9-r0 ca-certificates-bundle=20261020-r0 \
  e2fsprogs=1.47.2-r2 e2fsprogs-libs=1.47.2-r2 \
  git=2.49.1-r0 git-init-template=2.49.1-r0 gmp=6.3.0-r3 iproute2=6.15.0-r0 \
  iproute2-minimal=6.15.0-r0 iproute2-ss=6.15.0-r0 iproute2-tc=6.15.0-r0 \
  libblkid=2.41.6-r1 libcap2=2.78-r0 libcom_err=1.47.2-r2 \
  libcrypto3=3.5.10-r0 libcurl=8.14.1-r4 libeconf=0.6.3-r0 \
  jansson=2.14.1-r0 libelf=0.193-r0 libexpat=2.11.0-r0 libidn2=2.3.7-r0 \
  libmnl=1.0.5-r2 libncursesw=6.5_p20250503-r0 libnftnl=1.2.9-r0 \
  libpsl=0.21.5-r3 \
  libssl3=3.5.10-r0 libunistring=1.3-r0 libuuid=2.41.6-r1 \
  libxtables=1.8.11-r1 musl=1.2.5-r14 ncurses-terminfo-base=6.5_p20250503-r0 \
  nftables=1.1.3-r0 nghttp2-libs=1.69.0-r0 pcre2=10.46-r1 readline=8.2.13-r1 \
  ssl_client="$busybox" \
  zlib=1.4-r0 zstd-libs=1.6.0-r1
ram_packages() {
  action=$1
  set -- busybox="$busybox" busybox-binsh="$busybox" catatonit=0.2.1-r0 \
    execline=2.9.7.0-r0 execline-libs=2.9.7.0-r0 kmod=34.2-r0 \
    libcrypto3=3.5.10-r0 musl=1.2.5-r14 s6=2.13.2.0-r0 \
    s6-ipcserver=2.13.2.0-r0 s6-libs=2.13.2.0-r0 s6-rc=0.5.6.0-r0 \
    s6-rc-libs=0.5.6.0-r0 skalibs-libs=2.14.4.0-r0 xz-libs=5.8.5-r0 \
    zlib=1.4-r0 zstd-libs=1.6.0-r1
  if [ "$action" = pins ]; then
    printf '%s\n' "$@"
  else
    apk --root /ram --no-cache --initdb --no-scripts add "$@"
    # Reject new transitive dependencies until they have explicit pins.
    printf '%s\n' "$@" | sort >/expected
    awk '/^P:/ {name = substr($0, 3)} /^V:/ {print name "=" substr($0, 3)}' /ram/lib/apk/db/installed >/packages
    sort /packages >/installed
    diff -u /expected /installed
  fi
}
if [ "${PRINT_PINS:-}" = 1 ]; then
  ram_packages pins
  printf '%s\n' "$@"
  exit 0
fi
apk add --no-cache erofs-utils cpio gzip
mkdir -p root/etc/apk
cp -R /etc/apk/keys /etc/apk/repositories root/etc/apk/
# Alpine's runc is too old, so the image has the project's own release. The empty
# package records it. Without a version, apk gives it the time of the build.
apk --root /root --no-cache --initdb --force-non-repository add --virtual "runc=$runc_version"
apk --root /root --no-cache --no-scripts add "$@"
cp /input/runc root/usr/bin/runc
chmod 755 root/usr/bin/runc
chroot root /usr/bin/runc --version >/runc-version
cat /runc-version
if ! grep -qxF "runc version $runc_version" /runc-version; then
  echo "runc isn't version $runc_version, which its pin names" >&2
  exit 1
fi
# The package database is the image's record of versions and licenses. The
# release links libseccomp and libpathrs statically.
# apk gives the empty package a random checksum, so the release's takes its place.
sha1sum root/usr/bin/runc >/runc-sha1
cut -c1-40 /runc-sha1 >/runc-hex
xxd -r -p /runc-hex >/runc-csum
csum=Q1$(base64 /runc-csum)
sed -i "/^C:/{N;s|^C:.*\nP:runc\$|C:$csum\nP:runc|;}" root/lib/apk/db/installed
sed -i '/^P:runc$/,/^$/{s/^T:.*/T:runc, from its project release/;s/^L:.*/L:Apache-2.0 AND LGPL-2.1-or-later AND (MPL-2.0 OR LGPL-3.0-or-later)/;}' \
  root/lib/apk/db/installed
# This repository builds containerd, from the module that the guest's client has.
if grep '^P:containerd' root/lib/apk/db/installed; then
  echo "Alpine's containerd is in the image" >&2
  exit 1
fi
mkdir -p root/etc/containerd root/usr/share/afakt root/usr/share/licenses/containerd
install -m 644 /input/containerd.toml root/etc/containerd/config.toml
install -m 644 /input/LICENSE /input/NOTICE root/usr/share/licenses/containerd/
for program in containerd containerd-shim-runc-v2; do
  install -m 755 "/input/$program" "root/usr/bin/$program"
  chroot root "/usr/bin/$program" --version >/version
  if ! awk -v want="$containerd_version" '$NF == want {found = 1} END {exit !found}' /version; then
    echo "$program isn't version $containerd_version, which go.mod requires:" >&2
    cat /version >&2
    exit 1
  fi
  sha256sum "root/usr/bin/$program" >/digest
  read -r digest _ </digest
  # The program, its version, its license and its SHA-256.
  printf '%s\t%s\tApache-2.0\t%s\n' "$program" "$containerd_version" "$digest"
done >root/usr/share/afakt/containerd.tsv
chmod 644 root/usr/share/afakt/containerd.tsv
cat root/usr/share/afakt/containerd.tsv
# On ARM, containerd logs an error if it can't read the processor's variant.
mkdir -p root/proc
cp /proc/cpuinfo root/proc/
# The daemon only warns about a key that it doesn't know.
if ! chroot root /usr/bin/containerd config dump >/config 2>/warnings || [ -s /warnings ]; then
  cat /warnings >&2
  exit 1
fi
rm root/proc/cpuinfo
for setting in "version = 4" \
  "disabled_plugins = ['io.containerd.grpc.v1.transfer', 'io.containerd.transfer.v1.local', 'io.containerd.nri.v1.nri']"; do
  if ! grep -qxF "$setting" /config; then
    echo "containerd's configuration lacks: $setting" >&2
    exit 1
  fi
done
mkdir -p root/dev root/sys root/proc root/run root/tmp root/work root/var/lib root/root
ln -sf busybox root/bin/sh
for tool in mkdir cat sleep ln rm env id chmod cp mv grep sed tr basename dirname; do ln -sf busybox "root/bin/$tool"; done
ln -sfn /run root/var/run
mkfs.erofs -T0 -zlz4 --all-root /out/base root
bytes=$(stat -c%s /out/base)
if [ "$bytes" -ge 100000000 ]; then
  echo "the base has $bytes bytes, and has to stay below 100000000" >&2
  exit 1
fi
cp /input/kernel /out/kernel
mkdir -p ram/etc/apk ram/dev ram/proc ram/sys ram/new ram/base ram/scratch ram/run/service ram/packs
cp -R /etc/apk/keys /etc/apk/repositories ram/etc/apk/
ram_packages install
chroot /ram /usr/bin/catatonit --version
sh /input/services.sh ram/services
chroot /ram /usr/bin/s6-rc-compile /compiled /services
cp /input/*.cpio.gz ram/packs/
cp /input/SHA256SUMS ram/
(cd ram && sha256sum -c SHA256SUMS)
cp /input/load-modules.sh ram/
cp /input/init ram/init
cp /input/guest ram/guest
cp /input/launch ram/launch
chmod 755 ram/init ram/guest ram/launch
# Only the image with the new guest programs has it. init tells the two apart by it.
if [ -f /input/afakt-guest ]; then
  install -m 755 /input/afakt-guest ram/afakt-guest
fi
(cd ram && find . >/entries && sort /entries >/sorted && cpio -o -H newc </sorted >/archive && gzip -1c /archive >/out/initrd)
cd /out
wc -c base kernel initrd
printf "%s\n" "$arch" >architecture
sha256sum architecture base kernel initrd >SHA256SUMS
