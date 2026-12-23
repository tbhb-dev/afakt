#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs go generate on a copy of the sources, and compares each file that it
# writes with the one that Bazel built. Takes the go command and the sources.

set -euo pipefail

go=$PWD/$1
shift
tree=$TEST_TMPDIR/tree
for file in "$@"; do
  mkdir -p "$tree/$(dirname "$file")"
  cp -L "$file" "$tree/$file"
done

# The test has no vendor directory, so Go downloads what go.sum lists.
export HOME=$TEST_TMPDIR/home GOPATH=$TEST_TMPDIR/gopath GOCACHE=$TEST_TMPDIR/gocache
export GOFLAGS="-mod=mod -modcacherw" GOTOOLCHAIN=local
# Bazel passes the outer action environment to tests. This one needs to fetch
# modules, so keep any configured proxy but allow downloads.
if [[ ${GOPROXY:-} == off ]]; then
  unset GOPROXY
fi
(cd "$tree" && "$go" generate ./api/...)

written=$TEST_TMPDIR/written
(cd "$tree" && find api -name types.gen.go -o -path '*/gen/*.json') >"$written"
compared=0
while IFS= read -r file; do
  cmp "$file" "$tree/$file"
  compared=$((compared + 1))
done <"$written"

if ((compared == 0)); then
  echo "go generate wrote no files" >&2
  exit 1
fi
