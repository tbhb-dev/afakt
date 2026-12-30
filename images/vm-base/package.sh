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
build=$4
out=$5
# An image with the new guest programs also gets afakt-guest.
if [ -n "${AFAKT_GUEST:-}" ]; then
  cp "$AFAKT_GUEST" "$stage/input/afakt-guest"
fi
cp "$6" "$stage/input/launch"
cp "$7" "$stage/input/runc"
# The pin's URL is the one place that names runc's version.
runc_version=$(sed -n "s|.*/opencontainers/runc/releases/download/v\([^/]*\)/runc\.$arch\".*|\1|p" "$8")
if [ -z "$runc_version" ]; then
  echo "No runc pin for $arch in MODULE.bazel" >&2
  exit 1
fi
containerd_version=$(sh "$9" "${10}")
cp "${11}" "$stage/input/containerd"
cp "${12}" "$stage/input/containerd-shim-runc-v2"
shift 12
cp "$@" "$stage/input/"
# The digest names the same image at every registry. A failed pull costs the
# merge queue every run behind it, so Docker Hub gets three tries, each followed
# by a second registry.
digest=sha256:4b7ce07002c69e8f3d704a9c5d6fd3053be500b7f1c69fc0d80990c2ad8dd412
image=
for attempt in 1 2 3; do
  for registry in docker.io/library mirror.gcr.io/library; do
    if docker pull --quiet --platform "linux/$arch" "$registry/alpine@$digest" >/dev/null; then
      image=$registry/alpine@$digest
      break 2
    fi
  done
  if [ "$attempt" -eq 3 ]; then
    echo "No registry gave alpine@$digest" >&2
    exit 1
  fi
  sleep 10
done
docker run --rm --platform "linux/$arch" -i \
  -v "$stage/input:/input:ro" -v "$stage/out:/out" \
  "$image" \
  sh -s "$arch" "$runc_version" "$containerd_version" <"$build"
tar -C "$stage/out" -cf "$out" SHA256SUMS architecture base kernel initrd
