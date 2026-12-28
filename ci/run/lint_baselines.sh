#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
python="$PWD/$1"

cd "$GITHUB_WORKSPACE"
base=$(git merge-base "$BASE_SHA" "$GITHUB_SHA")
judge="$TEST_TMPDIR/judge"
mkdir "$judge"
git archive "$base" rules/lint rules/check_lint_baselines.py | tar -x -C "$judge"
BUILD_WORKSPACE_DIRECTORY=$PWD "$python" "$judge/rules/check_lint_baselines.py" "$base" "$GITHUB_SHA"
