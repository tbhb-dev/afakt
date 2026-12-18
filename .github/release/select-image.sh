#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

case "$IMAGE" in
vm-base-*)
  set -- images/vm-base/{BUILD.bazel,build.sh,package.sh,init} \
    cmd/afakt-guest-init internal/guest internal/domain/workload \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md'
  ;;
*) set -- "images/$IMAGE" ;;
esac
if git diff --quiet "$BEFORE" HEAD -- "$@"; then
  exit 0
else
  test "$?" = 1
fi
.github/release/version.sh
