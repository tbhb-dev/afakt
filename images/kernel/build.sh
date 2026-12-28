#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail
# Keep command stderr on Bazel's error stream and identify even silent failures.
trap 'printf "%s:%s: %s failed (exit %s)\n" "$0" "$LINENO" "$BASH_COMMAND" "$?" >&2' ERR

# Ubuntu 26.04 with OpenSSL >= 3.5, kmod, GNU cpio and the usual Kbuild dependencies.
out=$PWD/${1:?output directory}
tarball=$2
cert=$3
check=$4
toolchain=$5
packages=$6
target=$7
shift 7
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
umask 022
export LC_ALL=C TZ=UTC SOURCE_DATE_EPOCH=0
export KBUILD_BUILD_TIMESTAMP="1970-01-01 00:00:00 UTC" KBUILD_BUILD_VERSION=1
export KBUILD_BUILD_USER=afakt KBUILD_BUILD_HOST=afakt
export KCFLAGS="-fdebug-prefix-map=$work=." KAFLAGS="-fdebug-prefix-map=$work=."
case "$target" in
vz-arm64)
  export ARCH=arm64
  image=Image
  kernel=arch/arm64/boot/Image
  ;;
virtio-amd64 | hyperv-amd64)
  export ARCH=x86_64
  image=vmlinux
  kernel=vmlinux
  ;;
*) exit 2 ;;
esac

# Kbuild treats an absolute LLVM path ending in / as a prefix for every tool.
mkdir "$work/llvm"
tar -xf "$toolchain" -C "$work/llvm" --strip-components=1
export LLVM="$work/llvm/bin/"

# The packages for the BTF data link to the system's libelf. kmod is in /usr/sbin.
btf=$work/btf
for package in $packages; do dpkg-deb -x "$package" "$btf"; done
triple=$(uname -m)-linux-gnu
lib=$btf/usr/lib/$triple
ln -s "/usr/lib/$triple/libelf.so.1" "$lib/"
export PATH=$btf/usr/bin:$PATH:/usr/sbin LD_LIBRARY_PATH=$lib
export HOSTCFLAGS="-isystem $btf/usr/include" HOSTLDFLAGS="-L$lib"

tar -xf "$tarball" -C "$work" --strip-components=1
# Yama has no Kconfig knob for ptrace_scope. Check the pinned kernel boots in restricted mode.
yama=$work/security/yama/yama_lsm.c
if ! grep -Eq '^#define[[:space:]]+YAMA_SCOPE_RELATIONAL[[:space:]]+1$' "$yama" ||
  ! grep -Fxq 'static int ptrace_scope = YAMA_SCOPE_RELATIONAL;' "$yama"; then
  echo "Expected Yama to default to ptrace_scope=1" >&2
  exit 1
fi
cp "$cert" "$work/production.pem"
cat "$@" >"$work/spec"
make -s -C "$work" KCONFIG_ALLCONFIG=spec allnoconfig
bash "$check" "$target" "$work/.config"
grep -hE '^(CONFIG_|# CONFIG_)' "$@" >"$work/required"
while read -r option; do
  case "$option" in
  "# CONFIG_"*)
    symbol=${option#\# }
    ! grep -q "^${symbol%% is not set}=" "$work/.config"
    ;;
  *) grep -Fxq "$option" "$work/.config" ;;
  esac || {
    echo "Kconfig dropped $option" >&2
    exit 1
  }
done <"$work/required"

jobs=$(nproc)
make -s -C "$work" -j"$jobs" "$image" modules
openssl x509 -in "$cert" -outform DER | cmp - "$work/certs/x509_certificate_list"
mkdir -p "$out"
if [[ $kernel == vmlinux ]]; then
  "${LLVM}llvm-strip" -o "$out/kernel" "$work/vmlinux"
else
  cp "$work/$kernel" "$out/kernel"
fi
release=$(make -s -C "$work" kernelrelease)
make -s -C "$work" INSTALL_MOD_PATH="$work/mods" INSTALL_MOD_STRIP=1 modules_install
mods=$work/mods/lib/modules/$release
# Each pack holds its listed modules and their dependencies with a pack-local depmod, under
# lib/modules/RELEASE/afakt-pack/NAME/ so several packs can be appended to one initrd.
for config in "$@"; do
  list=${config%.config}.modules
  [[ -f $list ]] || continue
  pack=$(basename "$list" .modules)
  pack=${pack%%-*}
  stage=$work/stage/$pack
  mkdir -p "$stage/lib/modules/$release"
  grep -v '^#' "$list" | tr -s ' ' '\n' | sed '/^$/d' >"$work/$pack.list"
  while read -r module; do
    modprobe -d "$work/mods" -S "$release" --show-depends "$module" |
      while read -r op path _; do
        [[ $op == insmod ]] || continue
        file=${path#"$work/mods/"}
        mkdir -p "$stage/$(dirname "$file")"
        cp -n "$path" "$stage/$file"
      done
  done <"$work/$pack.list"
  cp "$mods"/modules.{order,builtin,builtin.modinfo} "$stage/lib/modules/$release/"
  depmod -b "$stage" "$release"
  final=$work/packs/$pack/lib/modules/$release/afakt-pack/$pack
  mkdir -p "$final"
  cp -a "$stage/lib/modules/$release/." "$final/"
  cp "$work/$pack.list" "$final/list"
  root=$work/packs/$pack
  find "$root" -mindepth 1 -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
  (cd "$root" && find . -mindepth 1 | sort | cpio --quiet -o -H newc -R 0:0 --reproducible | gzip -9n) \
    >"$out/$pack.cpio.gz"
done
# Preserve the digests at the producer boundary, using initramfs paths.
(cd "$out" && sha256sum ./*.cpio.gz | sed 's|  \./|  packs/|') >"$out/SHA256SUMS"
