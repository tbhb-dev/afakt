#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
cog="$PWD/$1"
gitleaks="$PWD/$2"
prek="$PWD/$3"
export PATH="$PWD/${4%/*}:$PATH"
export PREK_HOME="$TEST_TMPDIR/prek"

# Run fixers in a disposable checkout, preserving symlinks and executable bits.
git clone --quiet --local --no-checkout "$GITHUB_WORKSPACE" "$TEST_TMPDIR/repo"
cd "$TEST_TMPDIR/repo"
git checkout --quiet --detach "$GITHUB_SHA"
# Cog reads the local identity even for read-only verification.
git config user.name "Commit verifier"
git config user.email "verifier@example.invalid"
# Bazel supplies Ruff directly. Other local tools have separate Bazel tests.
sed 's/entry: mise exec -- ruff /entry: ruff /' .pre-commit-config.yaml >hooks.yaml
"$prek" run --config hooks.yaml --all-files \
  check-added-large-files check-case-conflict check-executables-have-shebangs \
  check-merge-conflict check-symlinks end-of-file-fixer fix-byte-order-marker \
  mixed-line-ending trailing-whitespace ruff-check ruff-format

git rev-list --no-merges "$BASE_SHA..$GITHUB_SHA" >"$TEST_TMPDIR/commits"
while read -r commit; do
  git show -s --format=%B "$commit" >"$TEST_TMPDIR/message"
  "$gitleaks" stdin --redact --no-banner --config .gitleaks.toml <"$TEST_TMPDIR/message"
  "$cog" verify --file "$TEST_TMPDIR/message"
done <"$TEST_TMPDIR/commits"
