#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks what lint-packages.sh selects in a repository of its own.
set -euo pipefail

script=$PWD/$1
cd "$TEST_TMPDIR"
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1
git init -q repo
cd repo
git config user.name test
git config user.email test@example.com

# expect WANT BASE: then drop the change.
expect() {
  local got
  got=$(bash "$script" "$2" 2>/dev/null)
  [[ $got == "$1" ]] || {
    echo "want $1, got $got" >&2
    exit 1
  }
  git reset -q --hard
  git clean -qfd
}

mkdir -p a b/testdata rules/go
touch a/BUILD.bazel a/a.go b/BUILD.bazel b/testdata/x .golangci.yml go.mod rules/go/x
git add -A
git commit -qm base

echo >>a/a.go
expect only:a HEAD
git mv a/a.go b/a.go
expect only:a,b HEAD
echo >>b/testdata/x
mkdir c && touch c/BUILD.bazel c/c.go
expect only:b,c HEAD
for file in a/BUILD.bazel:only:a .golangci.yml:all go.mod:all rules/go/x:all; do
  echo >>"${file%%:*}"
  expect "${file#*:}" HEAD
done
expect all HEAD
echo >>a/a.go
expect all nothing
