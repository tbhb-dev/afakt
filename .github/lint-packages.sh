#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: lint-packages.sh BASE
# Prints the value of AFAKT_LINT_PACKAGES for the change from BASE to the
# working tree: `only:` and the Bazel packages that hold a changed file, which
# //:golangci_lint_test and //:go_fix_test then check. It prints `all` when
# the change reaches how they check, or when it can't read the change.
set -euo pipefail

everything() {
  echo "lint-packages: checking every package: $1" >&2
  echo all
  exit 0
}

top=$(git rev-parse --show-toplevel) || everything 'no Git checkout'
cd "$top" || everything 'no Git checkout'
base=$(git merge-base "${1:-}" HEAD) || everything "no base '${1:-}'"
changed=$(mktemp) || everything 'no temporary file'
trap 'rm -f "$changed"' EXIT
{
  git -c core.quotePath=false diff --name-only --no-renames "$base" &&
    git -c core.quotePath=false ls-files --others --exclude-standard
} >"$changed" || everything 'git failed'
[[ -s $changed ]] || everything "no change from $base"

packages=()
while IFS= read -r path; do
  case $path in
  # The linters' configuration, versions and rules, and the Go version.
  *.golangci.yml | *go.mod | *.bzl | *MODULE.bazel* | *REPO.bazel | *bazelrc | .bazelversion | \
    BUILD.bazel | vendor/modules.txt | rules/go/* | third_party/*.patch | \
    .github/lint-packages.sh | .github/workflows/ci.yml)
    everything "$path changed"
    ;;
  *,* | '"'*) everything "can't list the package of $path" ;;
  *) ;;
  esac
  dir=$path
  while [[ $dir == */* ]]; do
    dir=${dir%/*}
    [[ ! -f $dir/BUILD.bazel && ! -f $dir/BUILD ]] || break
    [[ $dir == */* ]] || dir=''
  done
  [[ $dir != "$path" ]] || dir=''
  packages+=("$dir")
done <"$changed"

list=$(printf '%s\n' "${packages[@]}" | LC_ALL=C sort -u | paste -sd, -)
echo "lint-packages: checking $list" >&2
echo "only:$list"
