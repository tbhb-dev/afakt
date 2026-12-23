#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

case "$IMAGE" in
base-* | workload-*)
  # workload-alpine starts from base-alpine.
  set -- "images/$IMAGE" "images/${IMAGE/#workload-/base-}" cmd/af internal/cmd/af internal/cmdutil internal/support/errs \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md'
  ;;
vm-base-*)
  set -- images/vm-base/{BUILD.bazel,build.sh,package.sh,init,load-modules.sh,services.sh} images/kernel \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc third_party/rules_go_nogo.patch \
    cmd/afakt-guest-init cmd/afakt-launch internal/guest internal/domain/workload \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md'
  ;;
*) set -- "images/$IMAGE" ;;
esac
# A change to publishing or signing republishes every image, so latest carries a signature.
set -- "$@" .github/release/{push-built,sign-image}.sh
# Only a version carrying latest completed publication. A digest can carry
# several development tags when rebuilding produced identical bytes.
path="/orgs/tbhb-dev/packages/container/afakt-$IMAGE/versions"
if pages=$(gh api --paginate --slurp "$path"); then
  published=$(jq -r '
    [.[][] | .metadata.container.tags | select(index("latest")) | .[]
      | capture("^v[0-9]+[.][0-9]+[.]0-dev[.](?<count>[0-9]+)_(?<sha>[0-9a-f]{7,40})$")]
    | max_by(.count | tonumber).sha // empty' <<<"$pages")
  if [[ -n $published ]] && commit=$(git rev-parse --verify --quiet "$published^{commit}"); then
    if git diff --quiet "$commit" HEAD -- "$@"; then
      exit 0
    else
      test "$?" = 1
    fi
  fi
else
  # New packages have no versions endpoint yet.
  jq -e '(if type == "array" then .[0] else . end) | .status == "404" or .message == "Not Found"' <<<"$pages" >/dev/null || exit 1
fi
.github/release/version.sh
