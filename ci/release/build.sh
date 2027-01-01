#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

version=${1:?release version}

build_targets() {
  local platform=$1
  shift
  local flags=(--config=ci --remote_download_outputs=toplevel --stamp --embed_label="$version")
  if [[ $platform != darwin_arm64 ]]; then
    flags+=(--platforms="@rules_go//go/toolchain:$platform")
  fi
  bazel build "${flags[@]}" "$@"
  for target in "$@"; do
    label=${target##*/}
    name=${label%:*}
    binary=${label##*:}
    mkdir -p "out/$name"
    suffix=
    if [[ $platform == windows_amd64 ]]; then suffix=.exe; fi
    file="out/$name/$name-$platform$suffix"
    install -m 755 ".bazel-bin/cmd/$name/${binary}_/$binary$suffix" "$file"
    if [[ $platform == darwin_arm64 ]]; then
      # Only a program that starts virtual machines gets the entitlement.
      if [[ $name == afakt || $name == afakt-workload || $name == afakt-workload-next ]]; then
        sh cmd/afakt-workload/sign.sh "$file" --sign-only
        codesign --verify --strict "$file"
        # Verification alone also passes for what only Apple's linker signed.
        enabled=$(codesign --display --entitlements - --xml "$file" |
          plutil -extract 'com\.apple\.security\.virtualization' raw -expect bool -)
        [[ $enabled == true ]]
      fi
      actual=$("$file" --version)
      [[ $actual == "$version" ]]
    fi
  done
}

# Group targets only when they share the same .bazel-bin configuration.
# The guest pins its own architecture and Darwin mixes pure Go and cgo.
case "$(uname -s)" in
Linux)
  commands=(//cmd/afakt //cmd/afakt-server //cmd/afakt-worker //cmd/afakt-workload //cmd/afaktup
    //cmd/af-next //cmd/afakt-next //cmd/afakt-server-next //cmd/afakt-worker-next
    //cmd/afakt-workload-next //cmd/afakt-workload-proxy-next //cmd/afaktup-next)
  build_targets linux_amd64 "${commands[@]}"
  build_targets linux_amd64 //cmd/afakt-guest-init:guest_amd64
  build_targets linux_arm64 "${commands[@]}"
  build_targets linux_arm64 //cmd/afakt-guest-init
  build_targets windows_amd64 "${commands[@]}"
  bazel build --config=ci --remote_download_outputs=toplevel //ci/release:release_cloud_hypervisor
  mkdir -p out/cloud-hypervisor
  cp .bazel-bin/ci/release/cloud-hypervisor/{cloud-hypervisor-linux_amd64,cloud-hypervisor-linux_arm64,LICENSE-cloud-hypervisor-Apache-2.0,LICENSE-cloud-hypervisor-BSD-3-Clause} out/cloud-hypervisor/
  ;;
Darwin)
  build_targets darwin_arm64 //cmd/afakt
  build_targets darwin_arm64 //cmd/afakt-server
  build_targets darwin_arm64 //cmd/afakt-worker
  build_targets darwin_arm64 //cmd/afakt-workload
  build_targets darwin_arm64 //cmd/afaktup
  build_targets darwin_arm64 //cmd/af-next
  build_targets darwin_arm64 //cmd/afakt-next
  build_targets darwin_arm64 //cmd/afakt-server-next
  build_targets darwin_arm64 //cmd/afakt-worker-next
  build_targets darwin_arm64 //cmd/afakt-workload-next
  build_targets darwin_arm64 //cmd/afakt-workload-proxy-next
  build_targets darwin_arm64 //cmd/afaktup-next
  ;;
*) exit 1 ;;
esac
