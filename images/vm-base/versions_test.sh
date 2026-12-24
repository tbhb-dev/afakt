#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# The guest's containerd has to be the release whose client the guest has.
gomod=$1
shim=$2
wanted=$(awk '{sub(/^require[ \t]+/, "")} $1 == "github.com/containerd/containerd/v2" && $2 ~ /^v/ && !/\/\/ indirect/ {print $2}' "$gomod")
"$shim" --version >"$TEST_TMPDIR/version"
reported=$(awk '$1 == "Version:" {print $2}' "$TEST_TMPDIR/version")
if [ -z "$wanted" ] || [ "$reported" != "$wanted" ]; then
  echo "go.mod requires containerd '$wanted', and the shim reports '$reported'" >&2
  exit 1
fi
echo "go.mod and the shim: $reported"
