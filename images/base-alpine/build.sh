#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Make the layer that adds the locked packages and the run user to Alpine:
# build.sh JQ ROOTFS_SH OUT ARCH BASE_LAYOUT APK...
set -euo pipefail
umask 022
jq=$1 rootfs=$2 out=$3 arch=$4 layout=$5
shift 5
host=$(uname -m)
packages=()
for file; do
  case $file in
  */tools/"$host"/*) tool=$file ;;
  */tools/*) ;;
  *) packages+=("$PWD/$file") ;;
  esac
done
work=$(mktemp -d "${TMPDIR:-/tmp}/base-alpine.XXXXXX")
apk_dir=
trap 'rm -rf "$work" ${apk_dir:+"$apk_dir"}' EXIT
# Keep apk.static beside the output so the installation root can sit on a noexec tmpfs.
apk_dir=$(mktemp -d "$(dirname -- "$out")/apk.XXXXXX")
base=$work/base root=$work/root
"$rootfs" "$jq" "$layout" "$base"
cp -a "$base" "$root"
tar -xzf "$tool" -C "$apk_dir" sbin/apk.static
# apk checks each package's signature against the base image's keys. It runs no
# package scripts, so this works for both architectures on one machine.
# The locally supplied archives form a build layer; without
# --force-non-repository, apk refuses an installation root on tmpfs because the
# installed packages would disappear at reboot.
"$apk_dir/sbin/apk.static" --arch "$arch" --root "$root" --keys-dir "$base/etc/apk/keys" \
  --repositories-file /dev/null --no-network --no-cache --usermode --no-scripts \
  --force-non-repository add "${packages[@]}" >&2
# Adding files pins them by checksum. Name them plainly, so apk can upgrade them.
printf '%s\n' bash git | sort - "$base/etc/apk/world" >"$root/etc/apk/world"
echo /bin/bash >>"$root/etc/shells" # bash's install script does this.
echo 'agent:x:1000:1000::/home/agent:/bin/bash' >>"$root/etc/passwd"
echo 'agent:x:1000:' >>"$root/etc/group"
echo 'agent:!::0:::::' >>"$root/etc/shadow"
mkdir "$root/home/agent"
rm -f "$root/var/log/apk.log" "$root/lib/apk/db/lock" # They differ on each build.

# The layer holds only what's new or changed.
(cd "$root" && find . -mindepth 1 ! -path ./home/agent | LC_ALL=C sort) |
  while IFS= read -r path; do
    old=$base/$path new=$root/$path
    if [[ -L $new ]]; then
      # cmp follows links, so compare their targets.
      was=$(readlink "$old" || true) is=$(readlink "$new")
      [[ $was == "$is" ]] && continue
    elif [[ -d $new ]]; then
      [[ -d $old ]] && continue
    elif [[ -f $old ]] && cmp -s "$old" "$new"; then
      continue
    fi
    printf '%s\n' "$path"
  done >"$work/changed"
pack() { tar --numeric-owner --mtime=@0 --format=gnu --no-recursion -C "$root" "$@"; }
pack --owner=0 --group=0 -cf "$work/layer.tar" --verbatim-files-from -T "$work/changed"
pack --owner=1000 --group=1000 -rf "$work/layer.tar" ./home/agent
gzip -9nc "$work/layer.tar" >"$out"
