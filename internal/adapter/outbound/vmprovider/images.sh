#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Executed in a fresh private directory by the workload supervisor.
set -euo pipefail
assets=$1
arch=$2
image=$3
registry=ghcr.io/tbhb-dev/afakt
vm=$registry-vm-base-$arch
digest=$(oras resolve "$vm:latest")
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
cache="$assets/$arch-${digest#sha256:}.tar"
archive=$cache
if [[ ! -f $cache ]]; then
  oras pull "$vm@$digest" >&2
  archive=$arch.tar
fi
# Recompute the complete manifest in the order used by build.sh. Checking
# only the entries supplied by the archive would allow missing checksums.
if ! tar -xf "$archive" architecture base kernel initrd SHA256SUMS ||
  ! shasum -a 256 architecture base kernel initrd | cmp -s - SHA256SUMS ||
  [[ $(<architecture) != "$arch" ]]; then
  echo "VM archive failed verification for $arch" >&2
  rm -f "$archive"
  exit 1
fi
if [[ $archive != "$cache" ]]; then
  # Rename within the cache filesystem so concurrent boots see complete files.
  tmp=$(mktemp "$cache.XXXXXX")
  trap 'rm -f "$tmp"' EXIT
  mv "$archive" "$tmp"
  mv "$tmp" "$cache"
fi

for template in scratch workspace.ext4 workspaces; do
  ln -s "$assets/$template" "$template"
done

case "$image" in
'' | alpine | base-alpine | "$registry-base-alpine:latest") base=alpine ;;
ubuntu | base-ubuntu | "$registry-base-ubuntu:latest") base=ubuntu ;;
*)
  ln -s "$assets/oci" oci
  printf '%s\n' "$image"
  exit 0
  ;;
esac

repo=$registry-base-$base
digest=$(oras resolve --platform "linux/$arch" "$repo:latest")
oras cp --to-oci-layout "$repo@$digest" oci:base >&2
printf '%s@%s\n' "$base" "$digest"
