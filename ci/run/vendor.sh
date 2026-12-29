#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
go_runner="$PWD/$1"
gazelle="$PWD/$2"
rules_go_mod="$PWD/$3"
source ci/run/vendor-lib.sh

# The declared files are links into the repository. vendor/ isn't among them, because its
# manifest stands for it.
vendored=$(readlink -f go.mod)
vendored=${vendored%/go.mod}/vendor

# Run the script that Renovate runs, on a copy of the declared files. The copy lacks a file that
# nobody declared, so the test fails. In the repository, the script would find the file, and
# Bazel would keep an old result when the file changes.
mkdir -p "$TEST_TMPDIR/repo/rules/go"
cp -RL . "$TEST_TMPDIR/repo"
cp -L "$rules_go_mod" "$TEST_TMPDIR/repo/rules/go/go.mod"
cd "$TEST_TMPDIR/repo"

# vendor.sh runs `go` and, through its first argument, `bazel run` of Gazelle.
# The test gives it the Go program and Gazelle's binary, and no second Bazel.
mkdir "$TEST_TMPDIR/bin"
printf '#!/bin/sh\nexec "%s" "$@"\n' "$go_runner" >"$TEST_TMPDIR/bin/go"
printf '#!/bin/sh\nshift 4\nexec "%s" "$@"\n' "$gazelle" >"$TEST_TMPDIR/bin/bazel"
chmod +x "$TEST_TMPDIR/bin/go" "$TEST_TMPDIR/bin/bazel"
export PATH="$TEST_TMPDIR/bin:$PATH" GOTOOLCHAIN=local
export BUILD_WORKSPACE_DIRECTORY=$PWD BUILD_WORKING_DIRECTORY=$PWD GOMODCACHE="$TEST_TMPDIR/mod"

bash third_party/vendor.sh "$TEST_TMPDIR/bin/bazel"
diff -r --brief "$vendored" vendor
# `diff -r` sees neither a link nor the executable bit, and git tracks both.
describe "$vendored" >"$TEST_TMPDIR/describe.before"
describe vendor >"$TEST_TMPDIR/describe.after"
diff "$TEST_TMPDIR/describe.before" "$TEST_TMPDIR/describe.after"
