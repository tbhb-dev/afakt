#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Executed in a fresh private directory by the supervisor's caller: the worker
# or the command line.
set -euo pipefail
assets=$1
arch=$2
image=$3
registry=ghcr.io/tbhb-dev/afakt
vm=$registry-vm-base-$arch
digest=$(oras resolve "$vm:latest")
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "Invalid VM manifest digest: $digest" >&2
  exit 1
fi
cache="$assets/$arch-${digest#sha256:}.tar"
if ! oras manifest fetch --output manifest.json "$vm@$digest" >&2; then
  echo "VM manifest fetch failed for $digest" >&2
  exit 1
fi
if ! printf '%s  manifest.json\n' "${digest#sha256:}" | shasum -a 256 -c --status; then
  echo "VM manifest failed verification for $digest" >&2
  exit 1
fi
if ! layer=$(jq -er 'select(.layers | length == 1) | .layers[0] | select(.mediaType == "application/vnd.afakt.vm.v1.tar") | .digest' manifest.json) ||
  [[ ! $layer =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "Invalid VM archive layer for $digest" >&2
  exit 1
fi
rm manifest.json

archive=$arch.tar
cached=false
if [[ -f $cache ]]; then
  # Verify and unpack a private snapshot of the shared cache file.
  cp "$cache" "$archive"
  cached=true
elif ! oras pull "$vm@$digest" >&2; then
  echo "VM archive pull failed for $digest" >&2
  exit 1
fi
# Recompute the complete manifest in the order used by build.sh. Checking
# only the entries supplied by the archive would allow missing checksums.
if ! printf '%s  %s\n' "${layer#sha256:}" "$archive" | shasum -a 256 -c --status ||
  ! tar -xf "$archive" architecture base kernel initrd SHA256SUMS ||
  ! shasum -a 256 architecture base kernel initrd | cmp -s - SHA256SUMS ||
  [[ $(<architecture) != "$arch" ]]; then
  echo "VM archive failed verification for $digest (layer $layer)" >&2
  if $cached; then
    rm -f "$cache"
  fi
  rm -f "$archive"
  exit 1
fi
if $cached; then
  rm -f "$archive"
else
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
