#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

build="$PWD/$1"
cd "$TEST_TMPDIR"
status=0
for arch in amd64 arm64; do
  case "$arch" in
  amd64) alpine=x86_64 ;;
  arm64) alpine=aarch64 ;;
  esac
  PRINT_PINS=1 sh "$build" "$arch" >pins
  test -s pins
  for repo in main community; do
    curl -fsSL "https://dl-cdn.alpinelinux.org/alpine/v3.22/$repo/$alpine/APKINDEX.tar.gz" -o index.tar.gz
    tar -xOzf index.tar.gz APKINDEX
  done >index
  awk '/^P:/ {name = substr($0, 3)} /^V:/ {print name "=" substr($0, 3)}' index >available
  awk 'NR == FNR {seen[$0] = 1; next} !($0 in seen)' available pins >missing
  if [ -s missing ]; then
    echo "Missing Alpine 3.22 pins for $arch:"
    cat missing
    status=1
  fi
done
exit "$status"
