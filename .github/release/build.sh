#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

version=${1:?release version}
server_image=${2-}

work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/afakt-build.XXXXXX")
trap 'rm -rf "$work"' EXIT

# Read a target's default output path from BEP. Mixing pure Go binaries with
# server_index leaves .bazel-bin pointing at only one config, and omitting
# --platforms on x86_64 Linux makes cquery return multiple configs.
bep_output() {
  python3 - "$1" "$2" "$3" <<'PY'
import json
import sys
from urllib.parse import unquote, urlparse

bep_path, label, suffix = sys.argv[1:]
events = [json.loads(line) for line in open(bep_path)]
sets = {
    e["id"]["namedSet"]["id"]: e["namedSetOfFiles"]
    for e in events
    if "namedSetOfFiles" in e
}
matches = []
for e in events:
    if "completed" not in e or e["id"]["targetCompleted"]["label"] != label:
        continue
    for g in e["completed"].get("outputGroup", []):
        if g["name"] != "default":
            continue
        for fs in g.get("fileSets", []):
            for f in sets[fs["id"]].get("files", []):
                path = unquote(urlparse(f["uri"]).path)
                if path.endswith(suffix):
                    matches.append(path)
if len(matches) != 1:
    raise SystemExit(f"Expected 1 output for {label} ending in {suffix!r}, got {matches}")
print(matches[0])
PY
}

build_targets() {
  local platform=$1
  shift
  local verb=build bep="$work/bep.json" host_os host_arch
  local flags=(--config=ci --remote_download_outputs=toplevel --stamp --embed_label="$version")
  host_os=$(uname -s)
  host_arch=$(uname -m)
  # On x86_64 Linux, omitting --platforms matches the host platform so
  # //cmd/afakt:image_test can run in the same Bazel call without a second
  # toolchain or analysis-cache discard.
  if [[ $platform != darwin_arm64 ]] && ! [[ $platform == linux_amd64 && $host_os == Linux && $host_arch == x86_64 ]]; then
    flags+=(--platforms="@rules_go//go/toolchain:$platform")
  fi
  for target in "$@"; do
    if [[ $target == *_test ]]; then
      verb='test'
      break
    fi
  done
  bazel "$verb" "${flags[@]}" --build_event_json_file="$bep" "$@"
  for target in "$@"; do
    case $target in
    //cmd/afakt:server_index)
      if [[ -n $server_image ]]; then
        local index_json
        index_json=$(bep_output "$bep" "$target" "/index.json")
        rm -rf "$server_image"
        # Copy what Bazel's links point at into an OCI layout of plain files.
        cp -RL --no-preserve=mode "$(dirname "$index_json")" "$server_image"
      fi
      continue
      ;;
    //cmd/afakt:server_index.digest)
      if [[ -n $server_image ]]; then
        local digest_file
        digest_file=$(bep_output "$bep" "$target" ".json.sha256")
        cp "$digest_file" "$server_image.digest"
      fi
      continue
      ;;
    *_test) continue ;;
    esac
    local built_bin
    label=${target##*/}
    name=${label%:*}
    binary=${label##*:}
    full_label=$target
    if [[ $full_label != *:* ]]; then
      full_label="$target:$binary"
    fi
    mkdir -p "out/$name"
    suffix=
    if [[ $platform == windows_amd64 ]]; then suffix=.exe; fi
    file="out/$name/$name-$platform$suffix"
    built_bin=$(bep_output "$bep" "$full_label" "/$binary$suffix")
    install -m 755 "$built_bin" "$file"
    if [[ $platform == darwin_arm64 ]]; then
      sh cmd/afakt-workload/sign.sh "$file" --sign-only
      codesign --verify --strict "$file"
      # Verification alone also passes for what only Apple's linker signed.
      enabled=$(codesign --display --entitlements - --xml "$file" |
        plutil -extract 'com\.apple\.security\.virtualization' raw -expect bool -)
      [[ $enabled == true ]]
      actual=$("$file" --version)
      [[ $actual == "$version" ]]
    fi
  done
}

# Group targets only when they share the same .bazel-bin configuration.
# The guest pins its own architecture and Darwin mixes pure Go and cgo.
case "$(uname -s)" in
Linux)
  commands=(//cmd/afakt //cmd/afakt-workload)
  server_targets=(//cmd/afakt:server_index //cmd/afakt:server_index.digest //cmd/afakt:image_test)
  build_targets linux_amd64 "${commands[@]}" "${server_targets[@]}"
  build_targets linux_amd64 //cmd/afakt-guest-init:guest_amd64
  build_targets linux_arm64 "${commands[@]}"
  build_targets linux_arm64 //cmd/afakt-guest-init
  build_targets windows_amd64 "${commands[@]}"
  ;;
Darwin)
  build_targets darwin_arm64 //cmd/afakt
  build_targets darwin_arm64 //cmd/afakt-workload
  ;;
*) exit 1 ;;
esac
