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
# REUSE checks our own files. Read upstream license texts separately in
# this checkout, including those beneath nested Bazel packages.
if [[ -f vendor/modules.txt ]]; then
  git ls-files -z -- ':(icase,glob)vendor/**/LICENSE*' ':(icase,glob)vendor/**/LICENCE*' \
    ':(icase,glob)vendor/**/COPYING*' ':(exclude)vendor/*.go' >"$TEST_TMPDIR/licenses"
  if [[ ! -s $TEST_TMPDIR/licenses ]]; then
    echo "No vendored licenses found" >&2
    exit 1
  fi
  while IFS= read -r -d '' license; do
    if [[ -L $license ]] || ! grep -q '[^[:space:]]' "$license"; then
      echo "Invalid vendored license: $license" >&2
      exit 1
    fi
  done <"$TEST_TMPDIR/licenses"
fi

# Cog reads the local identity even for read-only verification.
git config user.name "Commit verifier"
git config user.email "verifier@example.invalid"
# Bazel supplies Ruff directly. Other local tools have separate Bazel tests.
sed 's/entry: mise exec -- ruff /entry: ruff /' .pre-commit-config.yaml >hooks.yaml
# A push to main reads every file, and other events read the files in the diff.
range=(--from-ref "$BASE_SHA" --to-ref "$GITHUB_SHA")
[[ ${GITHUB_EVENT_NAME:-push} != push ]] || range=(--all-files)
"$prek" run --config hooks.yaml "${range[@]}" \
  check-added-large-files check-case-conflict check-executables-have-shebangs \
  check-merge-conflict check-symlinks end-of-file-fixer fix-byte-order-marker \
  mixed-line-ending trailing-whitespace ruff-check ruff-format

git rev-list --no-merges "$BASE_SHA..$GITHUB_SHA" >"$TEST_TMPDIR/commits"
while read -r commit; do
  git show -s --format=%B "$commit" >"$TEST_TMPDIR/message"
  "$gitleaks" stdin --redact --no-banner --config .gitleaks.toml <"$TEST_TMPDIR/message"
  "$cog" verify --file "$TEST_TMPDIR/message"
done <"$TEST_TMPDIR/commits"
