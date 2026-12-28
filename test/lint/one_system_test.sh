#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: one_system_test.sh FILE...
# Bazel builds each of these Go files on one system only. Go has to leave it out
# on the others too, or //:nogo_windows_amd64_test and //:nogo_linux_arm64_test
# miss a file that `go vet` finds.
set -euo pipefail
(($#)) || { echo 'one_system_test: got no files' >&2 && exit 1; }
status=0
for file; do
  if [[ ! $file =~ _(linux|darwin|windows)(_[a-z0-9]+)?(_test)?\.go$ ]] && ! grep -q '^//go:build ' "$file"; then
    echo "$file: only one system builds it. Take target_compatible_with off its target, or name the system in the file's name or a build line" >&2
    status=1
  fi
done
exit "$status"
