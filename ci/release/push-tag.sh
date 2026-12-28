#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Pushes a release's signed tag, in at most three tries. A tag that's already
# there is fine, if it names the same commit.
#
# The job's token can't change workflows, so GitHub sometimes refuses a commit after
# main got other workflow files. Then the release stays without a tag: no server or
# worker updates to it, prune.py deletes its uploads after a day, and the release of
# main's newer commit replaces it.
set -euo pipefail

tag=${1:?usage: push-tag.sh TAG}
commit=$(git rev-parse --verify "refs/tags/$tag^{commit}")
for try in 1 2 3; do
  status=0
  output=$(git push origin "refs/tags/$tag" 2>&1) || status=$?
  echo "$output"
  ((status)) || exit 0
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
  elif [[ $output == *'refusing to allow a GitHub App to create or update workflow'* ]]; then
    main=$(git ls-remote origin refs/heads/main) || main=
    main=${main%%$'\t'*}
    if [[ -n $main && $main != "$commit" ]]; then
      echo "::warning::$tag stays without a tag, because GitHub refuses its workflow files. The next release replaces it."
      exit 0
    fi
  fi
  ((try == 3)) || sleep $((try * 10 + RANDOM % 10))
done
echo "::error::The push of $tag failed three times."
exit 1
