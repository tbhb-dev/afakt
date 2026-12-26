#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Loads and analyzes targets with `bazel build --nobuild` so a brief DNS or
# proxy outage gets another try before the real build or test runs
# (tbhb-dev/afakt#1415). Real build and test steps never retry a failure.
#
# Give the options and targets of the command that runs next, so that it finds
# its analysis done. Use fetch-retry.ps1 for a command that runs in PowerShell.
#
#   fetch-retry.sh [--output_base=DIR] --config=ci //pkg:target...
set -euo pipefail

# A startup option goes before the command.
bazel=(bazel)
if [[ ${1-} == --output_base=* ]]; then
  bazel+=("$1")
  shift
fi

: "${1:?Bazel build arguments}"
attempts=3
for ((attempt = 1; attempt <= attempts; attempt++)); do
  status=0
  "${bazel[@]}" build --nobuild "$@" || status=$?
  if ((status == 0)); then
    exit 0
  fi
  if ((attempt == attempts)); then
    exit "$status"
  fi
  echo "::warning::bazel build --nobuild failed (attempt $attempt of $attempts, exit $status); retrying in 30s" >&2
  sleep 30
done
