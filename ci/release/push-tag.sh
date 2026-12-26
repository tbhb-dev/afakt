#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Pushes a release's signed tag, in at most three tries. A tag that's already
# there is fine, if it names the same commit.
set -euo pipefail

tag=${1:?usage: push-tag.sh TAG}
commit=$(git rev-parse --verify "refs/tags/$tag^{commit}")
for try in 1 2 3; do
  ! git push origin "refs/tags/$tag" || exit 0
  # A push can fail after its tag arrived. The last line has the tag's commit.
  found=$(git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}") || found=
  found=${found##*$'\n'}
  found=${found%%$'\t'*}
  if [[ $found == "$commit" ]]; then
    echo "push-tag: $tag is already there"
    exit 0
  elif [[ -n $found ]]; then
    echo "::error::$tag already names another commit, $found."
    exit 1
  fi
  ((try == 3)) || sleep $((try * 10 + RANDOM % 10))
done
echo "::error::The push of $tag failed three times."
exit 1
