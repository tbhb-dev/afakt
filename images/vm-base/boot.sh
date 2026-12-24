#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail
# The workspace disk and the workload image need Docker and crane. A host
# without them sets VZ_INPUTS to a folder that `boot.sh --inputs DIR` filled.
inputs() {
  docker run --rm -v "$1:/out" alpine:3.22.2 sh -ec 'apk add --no-cache e2fsprogs; truncate -s 256M /out/workspace.ext4; mkfs.ext4 -qF /out/workspace.ext4'
  crane pull --platform linux/arm64 --format=oci golang@sha256:ac555adf0aa5588ce5c707a2534b7d2d6f9f3938faa3560ab12eedeb6a18541f "$1/oci"
}
if [[ $1 == --inputs ]]; then
  mkdir -p "$2"
  out=$(cd "$2" && pwd)
  inputs "$out"
  exit 0
fi
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
# The limits test checks the guest's programs against their pins.
source=$(dirname "$4")
runc=$(sed -n 's|.*/releases/download/v\([^/]*\)/runc\.arm64".*|\1|p' "$source/../../MODULE.bazel")
catatonit=$(sed -n 's/.*catatonit=\([0-9.]*\)-r.*/\1/p' "$source/build.sh")
[[ -n $runc && -n $catatonit ]]
containerd=$(sh "$source/containerd-version.sh" "$source/../../go.mod")
cp "$5" "$dir/afakt-limits"
cp "$1" "$dir/worker"
# Outside of Bazel, xcrun takes the Mac's everyday Xcode, so pass Bazel's pin.
xcode=$(sed -n 's/^build:macos --action_env=DEVELOPER_DIR=//p' "$source/../../.bazelrc")
DEVELOPER_DIR=${xcode:?.bazelrc pins no DEVELOPER_DIR for macOS} xcrun swiftc "$4" -o "$dir/boot"
codesign -f -s - --entitlements "$2" "$dir/boot"
tar -C "$dir" -xf "$3"
cd "$dir"
shasum -a 256 -c SHA256SUMS
if [[ -n ${VZ_INPUTS:-} ]]; then
  cp "$VZ_INPUTS/workspace.ext4" workspace.ext4
  cp -R "$VZ_INPUTS/oci" oci
else
  inputs "$dir"
fi
./worker image-disk
git init -b main seed
git -C seed -c user.name=test -c user.email=test@example.invalid commit --allow-empty -m seed
git clone --bare seed mirror
mkfile -n 2g scratch
./boot
git --git-dir=mirror show-ref --verify refs/heads/checkpoint
git --git-dir=mirror show-ref --verify refs/heads/capped
rm scratch
mkfile -n 2g scratch
VERIFY_ROOT=1 ./boot
# The last boot runs the limits test in place of the guest program, and needs no
# worker. An overlay on the initrd gives the image's own init the test and one step.
rm scratch
mkfile -n 2g scratch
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
LIMITS=1 ./boot 2>&1 | tee limits.log
grep -q -- '--- PASS: TestLimits ' limits.log
grep -q -- '--- PASS: TestPlugins ' limits.log
grep -q 'limits exit=0' limits.log
