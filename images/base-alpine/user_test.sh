#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Use bash, Git and the home folder as the run user: user_test.sh JQ ROOTFS_SH IMAGE ARCH.
set -euo pipefail
jq=$1 rootfs=$2 image=$3 arch=${4%_v8}
case $arch in
amd64) cpu=x86_64 ;;
arm64) cpu=aarch64 ;;
esac
read -r -d '' check <<'SCRIPT' || true
set -euo pipefail
test -n "$BASH_VERSION"
test "$(id -u):$(id -g):$(id -un)" = 1000:1000:agent
test "$HOME" = /home/agent
grep -qx /bin/bash /etc/shells
test -s /etc/ssl/certs/ca-certificates.crt
cd "$HOME"
git init -q repo
cd repo
echo hello >file
git add file
git -c user.name=test -c user.email=test@example.com commit -qm first
git format-patch -1 --stdout >../first.patch
grep -q '^Subject: \[PATCH\] first$' ../first.patch
test -x "$(git --exec-path)/git-remote-https"
echo "ok: $(git --version), bash $BASH_VERSION"
SCRIPT

# The home folder belongs to the run user, and the account files to root.
blobs=$image/blobs/sha256
digest=$("$jq" -er '.manifests[0].digest' "$image/index.json")
manifest=$blobs/${digest#sha256:}
layer=$("$jq" -er '.layers[-2].digest' "$manifest")
tar --numeric-owner -tvf "$blobs/${layer#sha256:}" ./home/agent ./etc/passwd >"$TEST_TMPDIR/owners"
grep -E '^drwxr-xr-x +1000/1000 .* \./home/agent/$' "$TEST_TMPDIR/owners"
grep -E '^-rw-r--r-- +0/0 .* \./etc/passwd$' "$TEST_TMPDIR/owners"

host=$(uname -m)
if [[ $host != "$cpu" && ! -e /proc/sys/fs/binfmt_misc/qemu-$cpu ]]; then
  echo "FAIL no $cpu emulator on $host" >&2
  exit 1
fi
if command -v docker && docker info >/dev/null 2>&1; then
  tag=user-test:$BASHPID
  # shellcheck disable=SC2016 # jq expands $tag.
  "$jq" --arg tag "$tag" '
    def blob: "blobs/sha256/" + (.digest | split(":")[1]);
    [{Config: (.config | blob), RepoTags: [$tag], Layers: [.layers[] | blob]}]
  ' "$manifest" >"$TEST_TMPDIR/manifest.json"
  tar -chf "$TEST_TMPDIR/image.tar" -C "$image" blobs -C "$TEST_TMPDIR" manifest.json
  docker load -i "$TEST_TMPDIR/image.tar"
  trap 'docker image rm "$tag" >/dev/null' EXIT
  docker run --rm --network none --user 1000:1000 --platform "linux/$arch" "$tag" bash -c "$check"
else
  # A user namespace gives the same IDs without Docker. It can't show what the
  # run user may not write, which the owners above cover.
  echo "Docker unavailable, entering the image with a user namespace"
  root=$TEST_TMPDIR/root
  "$rootfs" "$jq" "$image" "$root"
  : >"$root/dev/null"
  home=$(awk -F: '$3 == 1000 {print $6}' "$root/etc/passwd")
  unshare=$(command -v unshare)
  env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME="$home" \
    "$unshare" --user --map-user=1000 --map-group=1000 --root="$root" /bin/bash -c "$check"
fi
