#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Build the amd64 Alpine layer with TMPDIR on tmpfs:
# tmpfs_test.sh BUILD_SH JQ ROOTFS_SH BASE_LAYOUT APK...
set -euo pipefail
build_sh=$1 jq=$2 rootfs=$3 layout=$4
shift 4

min_mib=56
out=${TEST_TMPDIR:?}/amd64.tar.gz
listing=$TEST_TMPDIR/layer.list
tmpfs_work=
mount_point=
exec_probe=
cleanup() {
  rm -rf ${tmpfs_work:+"$tmpfs_work"} ${mount_point:+"$mount_point"} \
    ${exec_probe:+"$exec_probe"} "$out" "$listing"
}
trap cleanup EXIT

check_exec_dir() {
  local dir=$1
  exec_probe=$(mktemp -d "$dir/exec-probe.XXXXXX")
  printf '#!/bin/sh\nexit 0\n' >"$exec_probe/run"
  chmod +x "$exec_probe/run"
  if ! "$exec_probe/run"; then
    echo "FAIL output directory does not permit execution: $dir" >&2
    exit 1
  fi
  rm -rf "$exec_probe"
  exec_probe=
}

check_exec_dir "$TEST_TMPDIR"

# build.sh resolves package paths against $PWD, so run from the runfiles directory.
candidates=(/dev/shm)
[[ -z ${XDG_RUNTIME_DIR:-} ]] || candidates+=("$XDG_RUNTIME_DIR")
candidates+=("$TEST_TMPDIR")

for dir in "${candidates[@]}"; do
  [[ -d $dir && -w $dir ]] || continue
  fs_type=$(stat -f -c '%T' "$dir" 2>/dev/null) || continue
  [[ $fs_type == tmpfs ]] || continue
  candidate=$(mktemp -d "$dir/base-alpine-tmpfs.XXXXXX" 2>/dev/null) || continue
  free_mib=$(df -Pm "$candidate" | awk 'NR == 2 { print $4 }')
  if [[ $free_mib =~ ^[0-9]+$ ]] && ((free_mib >= min_mib)); then
    tmpfs_work=$candidate
    echo "Using existing tmpfs ($fs_type, ${free_mib} MiB free) at $tmpfs_work"
    break
  fi
  rm -rf "$candidate"
done

if [[ -n $tmpfs_work ]]; then
  TMPDIR=$tmpfs_work "$build_sh" "$jq" "$rootfs" "$out" x86_64 "$layout" "$@"
else
  mount_point=$(mktemp -d "$TEST_TMPDIR/tmpfs-mnt.XXXXXX")
  echo "No writable tmpfs with >=${min_mib} MiB free found; trying private unshare -rm mount"
  # The inner bash expands its own positional arguments and fs_type.
  # shellcheck disable=SC2016
  if ! command -v unshare >/dev/null ||
    ! unshare -rm bash -euo pipefail -c '
      mount -t tmpfs -o size=128m,mode=0700 tmpfs "$1"
      fs_type=$(stat -f -c "%T" "$1")
      [[ $fs_type == tmpfs ]] || { echo "FAIL expected tmpfs, got $fs_type" >&2; exit 1; }
      echo "Using private mount tmpfs ($fs_type) at $1"
      TMPDIR=$1 TAR_OPTIONS=--no-same-owner "$2" "$3" "$4" "$5" x86_64 "$6" "${@:7}"
    ' _ "$mount_point" "$build_sh" "$jq" "$rootfs" "$out" "$layout" "$@"; then
    echo "FAIL no writable tmpfs with >=${min_mib} MiB free and private unshare -rm tmpfs mount unavailable" >&2
    exit 1
  fi
fi

test -s "$out"
gzip -t "$out"
# Write the full listing before matching so an early grep exit cannot mask tar errors.
tar -tzf "$out" >"$listing"
grep -Fxq './bin/bash' "$listing"
grep -Fxq './etc/passwd' "$listing"
entries=$(wc -l <"$listing")
echo "ok: tmpfs layer passed gzip -t and tar listing ($entries entries)"
