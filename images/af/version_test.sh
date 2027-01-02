#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

image=$1
arch=${2%_v8}
expected=$(<"$3")
host=$(uname -m)
blobs=$image/blobs/sha256
digest=$(jq -er '.manifests[0].digest' "$image/index.json")
manifest=$blobs/${digest#sha256:}
config=$(jq -er '.config.digest' "$manifest")
jq -e --arg arch "$arch" '.os == "linux" and .architecture == $arch' "$blobs/${config#sha256:}" >/dev/null

# The af layer is last, so no later layer can mask the executable.
layer=$(jq -er '.layers[-1].digest' "$manifest")
path=usr/local/bin/af
tar --numeric-owner -tvf "$blobs/${layer#sha256:}" "$path" | grep -E '^-rwxr-xr-x +0/0 '
tar -xf "$blobs/${layer#sha256:}" -C "$TEST_TMPDIR" "$path"
binary=$TEST_TMPDIR/$path
case $arch in
amd64) machine='Advanced Micro Devices X86-64' cpu=x86_64 ;;
arm64) machine=AArch64 cpu=aarch64 ;;
esac
export LC_ALL=C
export AFAKT_OUTPUT=json # The binary in the image reads it, not AFAKT_NEXT_OUTPUT.
readelf -h "$binary" | grep -E "Machine: +$machine$"
headers=$(readelf -l -d "$binary")
if grep -E 'INTERP|NEEDED' <<<"$headers"; then
  echo "af must be statically linked" >&2
  exit 1
fi

if [[ $host == "$cpu" || -e /proc/sys/fs/binfmt_misc/qemu-$cpu ]]; then
  if command -v docker && docker info >/dev/null 2>&1; then
    tag=af-test:$BASHPID
    jq --arg tag "$tag" '
      def blob: "blobs/sha256/" + (.digest | split(":")[1]);
      [{Config: (.config | blob), RepoTags: [$tag], Layers: [.layers[] | blob]}]
    ' "$manifest" >"$TEST_TMPDIR/manifest.json"
    tar -chf "$TEST_TMPDIR/image.tar" -C "$image" blobs -C "$TEST_TMPDIR" manifest.json
    docker load -i "$TEST_TMPDIR/image.tar"
    trap 'docker image rm "$tag" >/dev/null' EXIT
    actual=$(docker run --rm --network none -e AFAKT_OUTPUT --platform "linux/$arch" "$tag" /usr/local/bin/af version)
  else
    echo "Docker unavailable, running the image executable directly"
    actual=$("$binary" version)
  fi
elif command -v "qemu-$cpu" || command -v "qemu-$cpu-static"; then
  emulator=$(command -v "qemu-$cpu" || command -v "qemu-$cpu-static")
  actual=$("$emulator" "$binary" version)
else
  echo "FAIL $image af version: no $cpu emulator on $host" >&2
  exit 1
fi
echo "$image af version: $actual"
[[ $actual == "{\"schema_version\":\"v1\",\"version\":\"${expected:-dev}\"}" ]]
