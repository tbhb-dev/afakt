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
      if [[ $name == afakt || $name == afakt-workload ]]; then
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

# The Linux bundle also holds the hypervisor that afakt-workload starts, with the
# license texts and copyright lines from the sources of the same release.
add_hypervisor() {
  local out=out/cloud-hypervisor repos sources program archive name
  local targets=(@cloud_hypervisor//file @cloud_hypervisor_source//file)
  bazel build --config=ci "${targets[@]}"
  repos=$(bazel info output_base)
  program=$(bazel cquery --config=ci --output=files "${targets[0]}")
  archive=$(bazel cquery --config=ci --output=files "${targets[1]}")
  sources=$(mktemp -d)
  tar -xJf "$repos/$archive" -C "$sources" --strip-components=1 --exclude='*/vendor'
  mkdir -p "$out"
  install -m 755 "$repos/$program" "$out/cloud-hypervisor-linux_amd64"
  for name in Apache-2.0 BSD-3-Clause; do
    install -m 644 "$sources/LICENSES/$name.txt" "$out/cloud-hypervisor-LICENSE-$name"
  done
  grep -rhE '^// (Portions )?Copyright' --include='*.rs' "$sources" |
    sed 's,^// ,,' | LC_ALL=C sort -u >"$out/cloud-hypervisor-LICENSE-COPYRIGHT"
  rm -rf "$sources"
}

# Group targets only when they share the same .bazel-bin configuration.
# The guest pins its own architecture and Darwin mixes pure Go and cgo.
case "$(uname -s)" in
Linux)
  commands=(//cmd/afakt //cmd/afakt-server //cmd/afakt-worker //cmd/afakt-workload //cmd/afaktup)
  build_targets linux_amd64 "${commands[@]}"
  build_targets linux_amd64 //cmd/afakt-guest-init:guest_amd64
  add_hypervisor
  build_targets linux_arm64 "${commands[@]}"
  build_targets linux_arm64 //cmd/afakt-guest-init
  build_targets windows_amd64 "${commands[@]}"
  ;;
Darwin)
  build_targets darwin_arm64 //cmd/afakt
  build_targets darwin_arm64 //cmd/afakt-server
  build_targets darwin_arm64 //cmd/afakt-worker
  build_targets darwin_arm64 //cmd/afakt-workload
  build_targets darwin_arm64 //cmd/afaktup
  ;;
*) exit 1 ;;
esac
