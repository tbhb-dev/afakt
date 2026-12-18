#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Only stable releases advance the minor series.
tags=$(git tag --merged HEAD --sort=-version:refname)
major=0 minor=0
while read -r tag; do
  if [[ $tag =~ ^v([0-9]+)\.([0-9]+)\.[0-9]+$ ]]; then
    major=${BASH_REMATCH[1]}
    minor=${BASH_REMATCH[2]}
    break
  fi
done <<<"$tags"
count=$(git rev-list --count HEAD)
sha=$(git rev-parse --short=7 HEAD)
version="v$major.$((minor + 1)).0-dev.$count+$sha"
echo "version=$version"
echo "image=${version/+/_}"
