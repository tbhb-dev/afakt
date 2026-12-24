#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs Vale on only the pushed or requested pages, with a filtered baseline.
# Generated from vale_files.sh.tpl by the vale_files rule; run with `bazel run`.

set -euo pipefail

runfiles=$PWD
git_dir="$runfiles/@@GIT_DIR@@"
vale_dir="$runfiles/@@VALE_DIR@@"
helper="$runfiles/@@HELPER@@"

export PATH="$git_dir:$vale_dir:$PATH"
export GIT_CONFIG_NOSYSTEM=1
export GIT_CONFIG_GLOBAL=/dev/null

status=0
"$helper" \
  --runfiles "$runfiles" \
  --vale-sh @@VALE_SH@@ \
  --config @@CONFIG@@ \
  --styles @@STYLES@@ \
  --words @@WORDS@@ \
  --accept @@ACCEPT@@ \
  @@BASELINE_ARGS@@ \
  @@PACKAGE_ARGS@@ \
  @@INCLUDE_ARGS@@ \
  -- "$@" || status=$?
exit "$status"
