#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
root="$PWD/$1"
rules="$PWD/$2"

# Gazelle reads the commit, so that the commit decides the result and the cache key.
git clone --quiet --local --no-checkout "$GITHUB_WORKSPACE" "$TEST_TMPDIR/repo"
cd "$TEST_TMPDIR/repo"
git checkout --quiet --detach "$GITHUB_SHA"
# Gazelle changes into BUILD_WORKSPACE_DIRECTORY, as `bazel run` has it.
export BUILD_WORKSPACE_DIRECTORY=$PWD
"$root" -mode=diff
"$rules" -mode=diff -repo_root "$PWD/rules/go" "$PWD/rules/go"
