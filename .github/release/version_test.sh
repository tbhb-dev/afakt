#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

script="$PWD/.github/release/version.sh"
dir=$(mktemp -d "${TEST_TMPDIR:?}/version.XXXXXX")
trap 'rm -rf "$dir"' EXIT
cd "$dir"
git init -q -b main
git config user.name test
git config user.email test@example.org
git config commit.gpgsign false
git config tag.gpgsign false
git commit -qm first --allow-empty
sha=$(git rev-parse --short=7 HEAD)
actual=$("$script")
[[ $actual == "version=v0.1.0-dev.1+$sha
image=v0.1.0-dev.1_$sha" ]]
git tag v1.9.3
git tag v1.10.2
git tag "v1.11.0-dev.1+$sha"
git commit -qm second --allow-empty
sha=$(git rev-parse --short=7 HEAD)
actual=$("$script")
[[ $actual == "version=v1.11.0-dev.2+$sha
image=v1.11.0-dev.2_$sha" ]]
