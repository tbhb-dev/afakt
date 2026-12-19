#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
arch=$1
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/input" "$stage/out"
cp "$2" "$stage/input/guest"
cp "$3" "$stage/input/init"
docker run --rm --platform "linux/$arch" -i \
  -v "$stage/input:/input:ro" -v "$stage/out:/out" \
  alpine@sha256:4b7ce07002c69e8f3d704a9c5d6fd3053be500b7f1c69fc0d80990c2ad8dd412 \
  sh -s "$arch" <"$4"
tar -C "$stage/out" -cf "$5" SHA256SUMS architecture base kernel initrd
