#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

keyring=$PWD/${1:?release keyring}
tarball=${2:?output tarball}
url=https://cdn.kernel.org/pub/linux/kernel/v7.x/linux-7.3.11.tar
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 3 "$url.xz" -o "$work/linux.tar.xz"
curl -fsSL --retry 3 "$url.sign" -o "$work/linux.tar.sign"
echo "8113b22d40f3b971283e134e5c666b3ad7f3874d9c1e9bbc0356ca3ff6cfc65e  $work/linux.tar.xz" | sha256sum -c -
xz -dc "$work/linux.tar.xz" >"$tarball"
# kernel.org/signature.html lists Greg Kroah-Hartman's stable release key
# 647F28654894E3BD457199BE38DBBDC86092693E. The signature covers the tar.
gpgv --keyring "$keyring" "$work/linux.tar.sign" "$tarball"
