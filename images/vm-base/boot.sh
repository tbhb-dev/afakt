#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cp "$1" "$dir/worker"
xcrun swiftc "$4" -o "$dir/boot"
codesign -f -s - --entitlements "$2" "$dir/boot"
tar -C "$dir" -xf "$3"
cd "$dir"
shasum -a 256 -c SHA256SUMS
docker run --rm -v "$dir:/out" alpine:3.22.2 sh -ec 'apk add --no-cache e2fsprogs; truncate -s 256M /out/workspace.ext4; mkfs.ext4 -qF /out/workspace.ext4'
crane pull --platform linux/arm64 --format=oci golang@sha256:ac555adf0aa5588ce5c707a2534b7d2d6f9f3938faa3560ab12eedeb6a18541f oci
git init -b main seed
git -C seed -c user.name=test -c user.email=test@example.invalid commit --allow-empty -m seed
git clone --bare seed mirror
mkfile -n 2g scratch
./boot
git -C mirror show-ref --verify refs/heads/checkpoint
git -C mirror show-ref --verify refs/heads/capped
rm scratch
mkfile -n 2g scratch
VERIFY_ROOT=1 ./boot
