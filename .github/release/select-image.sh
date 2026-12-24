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
    internal/support/{guestconn,safego,wire} api/guest ':(glob)api/*' \
    cmd/apigen internal/apigen internal/cmd/apigen third_party/oapi-codegen/go.{mod,sum} \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md' ':(exclude)images/kernel/erofstest'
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
# Only the build carrying latest completed publication. Without one, or without
# the package (3), publish.
scripts=$(dirname "$0")
status=0
build=$("$scripts/latest-build.sh" "$IMAGE") || status=$?
((status == 0 || status == 3)) || exit 1
if [[ -n $build ]] && commit=$(git rev-parse --verify --quiet "${build#* }^{commit}"); then
  if git diff --quiet "$commit" HEAD -- "$@"; then
    exit 0
  else
    test "$?" = 1
  fi
fi
.github/release/version.sh
