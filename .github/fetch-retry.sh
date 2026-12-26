#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Loads and analyzes targets with `bazel build --nobuild` so a brief DNS or
# proxy outage gets another try before the real build or test runs
# (tbhb-dev/afakt#1415). Real build and test steps never retry a failure.
#
#   fetch-retry.sh --config=ci //pkg:target...
set -euo pipefail

: "${1:?Bazel build arguments}"
attempts=3
for ((attempt = 1; attempt <= attempts; attempt++)); do
  status=0
  bazel build --nobuild "$@" || status=$?
  if ((status == 0)); then
    exit 0
  fi
  if ((attempt == attempts)); then
    exit "$status"
  fi
  echo "::warning::bazel build --nobuild failed (attempt $attempt of $attempts, exit $status); retrying in 30s" >&2
  sleep 30
done
