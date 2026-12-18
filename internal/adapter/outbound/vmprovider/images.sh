#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Executed in a fresh private directory by the workload supervisor.
set -euo pipefail
assets=$1
arch=$2
image=$3
registry=ghcr.io/tbhb-dev/afakt
oras pull "$registry-vm-base-$arch:latest" >&2
tar -xf "$arch.tar" architecture base kernel initrd SHA256SUMS
shasum -a 256 -c SHA256SUMS >&2
[[ $(<architecture) == "$arch" ]]
rm "$arch.tar"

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
