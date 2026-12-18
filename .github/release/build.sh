#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

version=${1:?release version}
for platform in linux_amd64 linux_arm64 windows_amd64 darwin_arm64; do
  flags=(--stamp --embed_label="$version")
  targets=(//cmd/afakt //cmd/afakt-workload)
  case "$platform" in
  linux_arm64) targets+=(//cmd/afakt-guest-init) ;;
  linux_amd64) targets+=(//cmd/afakt-guest-init:guest_amd64) ;;
  esac
  if [[ $platform != darwin_arm64 ]]; then
    flags+=(--platforms="@rules_go//go/toolchain:$platform")
  fi
  # Darwin mixes pure Go and cgo. Build each target alone so .bazel-bin
  # points to its own configuration.
  for target in "${targets[@]}"; do
    bazel build "${flags[@]}" "$target"
    label=${target##*/}
    name=${label%:*}
    binary=${label##*:}
    mkdir -p "out/$name"
    suffix=
    if [[ $platform == windows_amd64 ]]; then suffix=.exe; fi
    file="out/$name/$name-$platform$suffix"
    install -m 755 ".bazel-bin/cmd/$name/${binary}_/$binary$suffix" "$file"
    if [[ $platform == darwin_arm64 ]]; then
      sh cmd/afakt-workload/sign.sh "$file" --sign-only
      codesign --verify "$file"
      actual=$("$file" --version)
      [[ $actual == "$version" ]]
    fi
  done
done
