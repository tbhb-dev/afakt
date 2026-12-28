#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
root="$PWD/$1"
rules="$PWD/$2"

# The files that the test declares are the repository that gazelle reads. Gazelle
# changes into BUILD_WORKSPACE_DIRECTORY, as `bazel run` has it.
export BUILD_WORKSPACE_DIRECTORY=$PWD
"$root" -mode=diff
"$rules" -mode=diff -repo_root "$PWD/rules/go" "$PWD/rules/go"
