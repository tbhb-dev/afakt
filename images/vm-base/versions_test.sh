#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# The guest's containerd has to be the release whose client the guest has.
gomod=$1
modules=$2
daemon=$3
shim=$4
module=github.com/containerd/containerd/v2
wanted=$(awk -v module="$module" '{sub(/^require[ \t]+/, "")} $1 == module && $2 ~ /^v/ && !/\/\/ indirect/ {print $2}' "$gomod")
if [ -z "$wanted" ]; then
  echo "go.mod doesn't require $module" >&2
  exit 1
fi

check() {
  if [ "$2" != "$wanted" ]; then
    echo "go.mod requires containerd '$wanted', and $1 has '$2'" >&2
    exit 1
  fi
}
vendored=$(awk -v module="$module" '$1 == "#" && $2 == module {print $3}' "$modules")
check vendor/modules.txt "$vendored"
"$daemon" --version >"$TEST_TMPDIR/daemon"
reported=$(awk '{print $3}' "$TEST_TMPDIR/daemon")
check "the daemon" "$reported"
"$shim" --version >"$TEST_TMPDIR/shim"
reported=$(awk '$1 == "Version:" {print $2}' "$TEST_TMPDIR/shim")
check "the shim" "$reported"

# Containerd 2.3 writes version 4 of its configuration format.
"$daemon" config default >"$TEST_TMPDIR/config"
format=$(awk '$1 == "version" {print $3; exit}' "$TEST_TMPDIR/config")
if [ "$format" != 4 ]; then
  echo "the daemon's default configuration has version '$format', not 4" >&2
  exit 1
fi
echo "go.mod, vendor/modules.txt, the daemon and the shim: $wanted, configuration version $format"
