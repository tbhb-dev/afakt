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
cp "$1" "$dir/worker"
xcrun swiftc "$4" -o "$dir/boot"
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
