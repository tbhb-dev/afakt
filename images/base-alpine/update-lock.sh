#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Write apk.lock.json with the newest bash and git of the base image's Alpine
# release. Run it with: bazel run //images/base-alpine:update_lock
set -euo pipefail
umask 022
jq=$PWD/$1 rootfs=$PWD/$2
declare -A layouts=([x86_64]=$PWD/$3 [aarch64]=$PWD/$4)
host=$(uname -m)
lock=$BUILD_WORKSPACE_DIRECTORY/images/base-alpine/apk.lock.json
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
result='{"packages": {}, "tools": {}}'
# record KIND ARCH PACKAGE HASH adds one package to the lock.
record() {
  # shellcheck disable=SC2016 # jq expands its own variables.
  result=$("$jq" --arg k "$1" --arg a "$2" --arg n "$3" --arg h "$4" '.[$k][$a][$n] = $h' <<<"$result")
}
list() { awk -F: '$1 == "P" {p = $2} $1 == "V" {print p "-" $2}' "$1" | LC_ALL=C sort; }
for arch in x86_64 aarch64; do
  "$rootfs" "$jq" "${layouts[$arch]}" "$arch"
  release=$(<"$arch/etc/alpine-release")
  repository=https://dl-cdn.alpinelinux.org/alpine/v${release%.*}/main
  # The pinned hash is of this download. apk checks what it installs below.
  fetch() {
    curl --fail --silent --show-error --location --output "$1.apk" "$repository/$2/$1.apk" || return
    sha256sum "$1.apk" | cut -d' ' -f1
  }
  curl --fail --silent --show-error --location "$repository/$arch/APKINDEX.tar.gz" | tar -xzf - APKINDEX
  static=apk-tools-static-$(awk -F: '$1 == "P" {p = $2} $1 == "V" && p == "apk-tools-static" {print $2}' APKINDEX)
  hash=$(fetch "$static" "$arch")
  record tools "$arch" "$static" "$hash"
  if [[ $arch == "$host" ]]; then tar -xzf "$static.apk" sbin/apk.static; fi
  cp "$arch/lib/apk/db/installed" "$arch.before"
done
for arch in x86_64 aarch64; do
  sbin/apk.static --arch "$arch" --root "$work/$arch" --keys-dir "$work/$arch/etc/apk/keys" \
    --repositories-file /dev/null --repository "$repository" --no-cache --usermode --no-scripts add bash git >&2
  list "$arch.before" >before
  list "$arch/lib/apk/db/installed" >after
  added=$(LC_ALL=C comm -13 before after)
  for package in $added; do
    hash=$(fetch "$package" "$arch")
    record packages "$arch" "$package" "$hash"
  done
done
# shellcheck disable=SC2016 # jq expands $r.
"$jq" -S --arg r "$repository" '.repository = $r' <<<"$result" >"$lock"
