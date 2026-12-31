#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail
# Boots the guest's kernel with the limits test in place of the guest program.
# The workspace disk needs Docker. A host without it sets VZ_INPUTS to a folder
# that `boot.sh --inputs DIR` filled, which also has the image for other tests.
# With an empty archive argument, VZ_IMAGE names a prepared one.
workspace() {
  docker run --rm -v "$1:/out" alpine:3.22.2 sh -ec 'apk add --no-cache e2fsprogs; truncate -s 256M /out/workspace.ext4; mkfs.ext4 -qF /out/workspace.ext4'
}
if [[ $1 == --inputs ]]; then
  mkdir -p "$2"
  out=$(cd "$2" && pwd)
  workspace "$out"
  crane pull --platform linux/arm64 --format=oci golang@sha256:ac555adf0aa5588ce5c707a2534b7d2d6f9f3938faa3560ab12eedeb6a18541f "$out/oci"
  exit 0
fi
image=${2:-${VZ_IMAGE:?set VZ_IMAGE to a prepared vm-base archive}}
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
# The limits test checks the guest's programs against their pins.
source=$(dirname "$3")
runc=$(sed -n 's|.*/releases/download/v\([^/]*\)/runc\.arm64".*|\1|p' "$source/../../MODULE.bazel")
catatonit=$(sed -n 's/.*catatonit=\([0-9.]*\)-r.*/\1/p' "$source/build.sh")
[[ -n $runc && -n $catatonit ]]
containerd=$(sh "$source/containerd-version.sh" "$source/../../go.mod")
cp "$4" "$dir/afakt-limits"
# Outside of Bazel, xcrun takes the Mac's everyday Xcode, so pass Bazel's pin.
xcode=$(sed -n 's/^build:macos --action_env=DEVELOPER_DIR=//p' "$source/../../.bazelrc")
DEVELOPER_DIR=${xcode:?.bazelrc pins no DEVELOPER_DIR for macOS} xcrun swiftc "$3" -o "$dir/boot"
codesign -f -s - --entitlements "$1" "$dir/boot"
tar -C "$dir" -xf "$image"
cd "$dir"
shasum -a 256 -c SHA256SUMS
if [[ -n ${VZ_INPUTS:-} ]]; then
  cp "$VZ_INPUTS/workspace.ext4" workspace.ext4
else
  workspace "$dir"
fi
# By its path, because a Bazel test's PATH has no /usr/sbin.
/usr/sbin/mkfile -n 2g scratch
# An overlay on the initrd gives the image's own init the test and one step.
mkdir limits
mv afakt-limits limits/
gzip -dc initrd | (cd limits && cpio -idm init)
# The step makes the folders and brings up the loopback interface, as the guest
# program does. It runs once /dev is in the new root, and powers off.
step="cp /afakt-limits /new/sbin/ && chroot /new /bin/busybox sh -c 'mkdir -p /work/workspace /work/result && ip link set lo up && AFAKT_RUNC=$runc AFAKT_CATATONIT=$catatonit AFAKT_CONTAINERD=$containerd /sbin/afakt-limits -test.v; echo limits exit=\$?; /bin/busybox poweroff -f' >/new/dev/console 2>&1"
STEP=$step awk '/^exec switch_root / { print ENVIRON["STEP"]; found = 1 } { print } END { exit !found }' \
  limits/init >limits/new
mv limits/new limits/init
chmod 755 limits/init limits/afakt-limits
(cd limits && printf '%s\n' init afakt-limits | cpio -o -H newc | gzip -1) >>initrd
./boot 2>&1 | tee limits.log
grep -q -- '--- PASS: TestLimits ' limits.log
grep -q -- '--- PASS: TestPlugins ' limits.log
grep -q 'limits exit=0' limits.log
