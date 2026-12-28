#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
go_runner="$PWD/$1"
gazelle="$PWD/$2"

# The declared files are links into the repository. Copy the repository, and run the
# script that Renovate runs on the copy.
repo=$(readlink -f go.mod)
repo=$(dirname "$repo")
mkdir "$TEST_TMPDIR/repo"
tar -C "$repo" --exclude=.git --exclude='bazel-*' --exclude='.bazel-*' --exclude=.worktrees -cf - . |
  tar -C "$TEST_TMPDIR/repo" -xf -
cd "$TEST_TMPDIR/repo"
cp -a vendor "$TEST_TMPDIR/vendor.before"

# vendor.sh runs `go` and, through its first argument, `bazel run` of Gazelle.
# The test gives it the Go program and Gazelle's binary, and no second Bazel.
mkdir "$TEST_TMPDIR/bin"
printf '#!/bin/sh\nexec "%s" "$@"\n' "$go_runner" >"$TEST_TMPDIR/bin/go"
printf '#!/bin/sh\nshift 4\nexec "%s" "$@"\n' "$gazelle" >"$TEST_TMPDIR/bin/bazel"
chmod +x "$TEST_TMPDIR/bin/go" "$TEST_TMPDIR/bin/bazel"
export PATH="$TEST_TMPDIR/bin:$PATH" GOTOOLCHAIN=local
export BUILD_WORKSPACE_DIRECTORY=$PWD BUILD_WORKING_DIRECTORY=$PWD GOMODCACHE="$TEST_TMPDIR/mod"

bash third_party/vendor.sh "$TEST_TMPDIR/bin/bazel"
diff -r --brief "$TEST_TMPDIR/vendor.before" vendor
