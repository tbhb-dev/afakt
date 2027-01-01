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
vm-base-next-*)
  # images_test.sh checks this list against the packages that the next images' programs build from.
  set -- images/vm-base/{BUILD.bazel,build.sh,package.sh,init,load-modules.sh,services.sh} images/kernel \
    images/vm-base/containerd{-version.sh,.toml} vendor.bzl third_party/vendor.sh \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc third_party/rules_go_nogo.patch \
    cmd/afakt-guest-init-next cmd/afakt-guest-next cmd/afakt-guest cmd/afakt-entrypoint \
    internal/guestclient internal/httpapi/guest \
    ':(glob)internal/modules/workloads/*' internal/modules/workloads/afakt{entrypoint,guest,guestinit} \
    internal/modules/workloads/internal/{entrypoint,guest} internal/platform/{bytesize,capture,safego} internal/platform/spiffe/guestcheck \
    api/guest ':(glob)api/*' \
    cmd/apigen internal/apigen internal/cmd/apigen third_party/oapi-codegen/go.{mod,sum} \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md' ':(exclude)images/kernel/erofstest'
  ;;
vm-base-*)
  # images_test.sh checks this list against the packages that the image's programs build from.
  # go.mod stands for vendor/, and oapi-codegen writes the code of api/guest.
  set -- images/vm-base/{BUILD.bazel,build.sh,package.sh,init,load-modules.sh,services.sh} images/kernel \
    images/vm-base/containerd{-version.sh,.toml} vendor.bzl third_party/vendor.sh \
    go.mod go.sum MODULE.bazel MODULE.bazel.lock .bazelrc .bazelversion rules/preset.bazelrc third_party/rules_go_nogo.patch \
    cmd/afakt-guest-init cmd/afakt-launch internal/guest internal/domain/{typeid,workload} \
    internal/support/{capture,guestconn,safego,wire} api/guest ':(glob)api/*' \
    cmd/apigen internal/apigen internal/cmd/apigen third_party/oapi-codegen/go.{mod,sum} \
    ':(exclude)**/*_test.go' ':(exclude)**/*.md' ':(exclude)images/kernel/erofstest'
  ;;
*) set -- "images/$IMAGE" ;;
esac
# Skip the kernel configuration that only another host's image reads.
case "$IMAGE" in
vm-base-hyperv-amd64 | vm-base-next-hyperv-amd64)
  set -- "$@" ':(exclude)images/kernel/virtio-amd64.config' ':(exclude)images/kernel/vz-arm64.config' \
    ':(exclude)images/kernel/gpu-virtio.*'
  ;;
vm-base-*) set -- "$@" ':(exclude)images/kernel/hyperv-amd64.config' ;;
esac
# A change to publishing or signing republishes every image, so latest carries a signature.
set -- "$@" ci/release/{push-built,sign-image}.sh
# Only the build carrying latest completed publication. Without one, or without
# the package (3), publish. Treat registry read failures as fatal.
scripts=$(dirname "$0")
latest_build() {
  local status=0 out
  out=$("$scripts/latest-build.sh" "$1" "${2:-latest}") || status=$?
  case $status in
  0) printf '%s\n' "$out" ;;
  3) ;;
  *) return "$status" ;;
  esac
}
build=""
case "$IMAGE" in
vm-base-amd64 | vm-base-arm64)
  # Rebuild both architectures whenever their latest tags disagree so a partial
  # failure or cancelled signing never strands a guest fix.
  amd64=$(latest_build vm-base-amd64)
  arm64=$(latest_build vm-base-arm64)
  if [[ -n $amd64 && $amd64 == "$arm64" ]]; then
    build=$amd64
  fi
  ;;
vm-base-next-amd64 | vm-base-next-arm64)
  amd64=$(latest_build vm-base-amd64 next)
  arm64=$(latest_build vm-base-arm64 next)
  if [[ -n $amd64 && $amd64 == "$arm64" ]]; then
    build=$amd64
  fi
  ;;
vm-base-next-hyperv-amd64)
  # It shares the package of today's Hyper-V image, and isn't part of the pair.
  build=$(latest_build vm-base-hyperv-amd64 next)
  ;;
*)
  build=$(latest_build "$IMAGE")
  ;;
esac
if [[ -n $build ]] && commit=$(git rev-parse --verify --quiet "${build#* }^{commit}"); then
  if git diff --quiet "$commit" HEAD -- "$@"; then
    exit 0
  else
    test "$?" = 1
  fi
fi
case "$IMAGE" in
vm-base-next-*) ci/release/version.sh | sed 's/^image=/&next-/' ;;
*) ci/release/version.sh ;;
esac
