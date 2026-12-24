#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# Print the version of containerd that go.mod requires directly. The guest's
# client, daemon and shim all have it.
gomod=${1:?go.mod}
module=github.com/containerd/containerd/v2
version=$(awk -v module="$module" '{sub(/^require[ \t]+/, "")} $1 == module && $2 ~ /^v/ && !/\/\/ indirect/ {print $2}' "$gomod")
if [ -z "$version" ]; then
  echo "$gomod doesn't require $module" >&2
  exit 1
fi
echo "$version"
