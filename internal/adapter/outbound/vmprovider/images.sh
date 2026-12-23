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
# The caller puts the reason in its error. Pass only fixed words, names built
# above and checked digests: other text can carry a credential.
fail() {
  echo "$1" >&2
  echo "$1" >reason
  exit 1
}
digest=$(oras resolve "$vm:latest") || fail "VM manifest resolve failed for $vm"
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  fail "Invalid VM manifest digest for $vm"
fi
cache="$assets/$arch-${digest#sha256:}.tar"
if ! oras manifest fetch --output manifest.json "$vm@$digest" >&2; then
  fail "VM manifest fetch failed for $digest"
fi
if ! printf '%s  manifest.json\n' "${digest#sha256:}" | shasum -a 256 -c --status; then
  fail "VM manifest failed verification for $digest"
fi
if ! layer=$(jq -er 'select(.layers | length == 1) | .layers[0] | select(.mediaType == "application/vnd.afakt.vm.v1.tar") | .digest' manifest.json) ||
  [[ ! $layer =~ ^sha256:[0-9a-f]{64}$ ]]; then
  fail "Invalid VM archive layer for $digest"
fi
rm manifest.json

archive=$arch.tar
cached=false
if [[ -f $cache ]]; then
  # Verify and unpack a private snapshot of the shared cache file.
  cp "$cache" "$archive"
  cached=true
elif ! oras pull "$vm@$digest" >&2; then
  fail "VM archive pull failed for $digest"
fi
# Recompute the complete manifest in the order used by build.sh. Checking
# only the entries supplied by the archive would allow missing checksums.
if ! printf '%s  %s\n' "${layer#sha256:}" "$archive" | shasum -a 256 -c --status ||
  ! tar -xf "$archive" architecture base kernel initrd SHA256SUMS ||
  ! shasum -a 256 architecture base kernel initrd | cmp -s - SHA256SUMS ||
  [[ $(<architecture) != "$arch" ]]; then
  if $cached; then
    rm -f "$cache"
  fi
  rm -f "$archive"
  fail "VM archive failed verification for $digest (layer $layer)"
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
# "afakt vmimage" counts workloads by this record. Without it the count is
# unknown, so a failed write must not fail the boot.
echo "$digest" >vm-image || :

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
digest=$(oras resolve --platform "linux/$arch" "$repo:latest") || fail "Base image resolve failed for $repo"
oras cp --to-oci-layout "$repo@$digest" oci:base >&2 || fail "Base image copy failed for $repo"
printf '%s@%s\n' "$base" "$digest"
