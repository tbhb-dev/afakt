#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Unpack every layer of a one-platform OCI layout: rootfs.sh JQ LAYOUT DIR.
set -euo pipefail
jq=$1 blobs=$2/blobs/sha256 root=$3
digest=$("$jq" -er '.manifests[0].digest' "$2/index.json")
mkdir -p "$root"
for layer in $("$jq" -er '.layers[].digest' "$blobs/${digest#sha256:}"); do
  # -p keeps each file's mode, whatever the caller's umask.
  tar -xpf "$blobs/${layer#sha256:}" -C "$root"
done
