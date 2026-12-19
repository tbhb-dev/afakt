#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Install the OpenSSL release the signing runner's sign-file links, for verify_vm.py: OpenSSL 3.x
# can't verify the ML-DSA CMS signatures the kernel accepts. Prints the directory to put on PATH.
prefix=${1:?install prefix}
version=4.1.1
sha256=cb6a1080edd2f71fd0cf785d57df479fe67998aa166151f407cb50e50db8fc62
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 3 -o "$work/openssl.tar.gz" \
  "https://github.com/openssl/openssl/releases/download/openssl-$version/openssl-$version.tar.gz"
echo "$sha256  $work/openssl.tar.gz" | sha256sum -c - >&2
tar -xzf "$work/openssl.tar.gz" -C "$work"
(
  cd "$work/openssl-$version"
  ./Configure no-shared no-module no-tests --prefix="$prefix" --libdir=lib >&2
  jobs=$(nproc)
  make -s -j"$jobs" install_sw >&2
)
"$prefix/bin/openssl" version >&2
echo "$prefix/bin"
