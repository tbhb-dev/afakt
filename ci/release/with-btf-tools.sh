#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# with-btf-tools.sh ARCH BAZEL_COMMAND...: run Bazel so it can build a guest kernel.
# Hosted kernel builds use native Ubuntu 26.04 for OpenSSL 3.5. Stage the
# missing BTF tools and ELF headers without changing the runner's packages.
arch=${1:?guest architecture}
shift
: "${1:?Bazel command}"
# The path is in the kernel's action key, so a random one would never hit the cache.
work=${RUNNER_TEMP:?}/btf
mkdir "$work"
trap 'rm -rf "$work"' EXIT
stage_package() {
  curl -fsSL --retry 3 "$mirror/pool/$1" -o "$work/package.deb"
  echo "$2  $work/package.deb" | sha256sum -c -
  dpkg-deb -x "$work/package.deb" "$work"
}
case "$arch" in
amd64)
  mirror=https://archive.ubuntu.com/ubuntu
  triple=x86_64-linux-gnu
  stage_package universe/d/dwarves/pahole_1.31-2ubuntu1_amd64.deb \
    dd3396a360290f7c04b1d55b836311e5da0ad15f93648d6f061f15c8554a9833
  stage_package universe/d/dwarves/libdwarves1_1.31-2ubuntu1_amd64.deb \
    f6b00e79db3d3683619918d14c32ab13871550591d1a1ffea855ac7a03e6244d
  stage_package main/e/elfutils/libelf-dev_0.194-4_amd64.deb \
    5a67bec4ff050ae031206f05e4d6ea79aa15b1d1dbd503bdac955966aa7a8699
  ;;
arm64)
  mirror=https://ports.ubuntu.com/ubuntu-ports
  triple=aarch64-linux-gnu
  stage_package universe/d/dwarves/pahole_1.31-2ubuntu1_arm64.deb \
    1be97ebd29f64c1accef581f2aaff7f2e067eb3d52a36958546c4ed3023e5985
  stage_package universe/d/dwarves/libdwarves1_1.31-2ubuntu1_arm64.deb \
    3c898cd90c809e581cf20efc05441d3eb58d7768001901fee3855a0db102eb20
  stage_package main/e/elfutils/libelf-dev_0.194-4_arm64.deb \
    4a0b597340d8cc2692586fc03ad3d0a379b90ba5942385a5c4fc129683124c5f
  ;;
*) exit 2 ;;
esac

# The development package links to the runner's libelf runtime.
lib=$work/usr/lib/$triple
ln -s "/usr/lib/$triple/libelf.so.1" "$lib/"
LD_LIBRARY_PATH=$lib "$work/usr/bin/pahole" --version
bazel "$@" \
  --action_env=PATH="$work/usr/bin:$PATH" \
  --action_env=LD_LIBRARY_PATH="$lib" \
  --action_env=HOSTCFLAGS="-isystem $work/usr/include" \
  --action_env=HOSTLDFLAGS="-L$lib"
