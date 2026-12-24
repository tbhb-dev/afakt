#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

case "$IMAGE" in
base-*)
  set -- "images/$IMAGE" cmd/af internal/cmd/af internal/cmdutil internal/support/errs \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md'
  ;;
vm-base-*)
  # images_test.sh checks this list against the packages that the image's programs build from.
  # go.mod stands for vendor/, and oapi-codegen writes the code of api/guest.
  set -- images/vm-base/{BUILD.bazel,build.sh,package.sh,init,load-modules.sh,services.sh} images/kernel \
    images/vm-base/containerd{-version.sh,.toml} vendor.bzl third_party/vendor.sh \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc third_party/rules_go_nogo.patch \
    cmd/afakt-guest-init cmd/afakt-launch internal/guest internal/domain/{typeid,workload} \
    internal/support/{guestconn,wire} api/guest ':(glob)api/*' \
    cmd/apigen internal/apigen internal/cmd/apigen third_party/oapi-codegen/go.{mod,sum} \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md'
  # Skip the kernel configuration that only another host's image reads.
  if [[ $IMAGE == vm-base-hyperv-amd64 ]]; then
    set -- "$@" ':(exclude)images/kernel/virtio-amd64.config' ':(exclude)images/kernel/vz-arm64.config' \
      ':(exclude)images/kernel/gpu-virtio.*'
  else
    set -- "$@" ':(exclude)images/kernel/hyperv-amd64.config'
  fi
  ;;
*) set -- "images/$IMAGE" ;;
esac
# A change to publishing or signing republishes every image, so latest carries a signature.
set -- "$@" .github/release/{push-built,sign-image}.sh
# Only a version carrying latest completed publication. A digest can carry
# several development tags when rebuilding produced identical bytes.
path="/orgs/tbhb-dev/packages/container/afakt-$IMAGE/versions?per_page=100"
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
