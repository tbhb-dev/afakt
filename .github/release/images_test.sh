#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

root=$PWD
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"
git init -q -b main
git config user.name test
git config user.email test@example.org
git config commit.gpgsign false
mkdir -p .github/release images/{vm-base,base-alpine} internal/guest
cp "$root/.github/release/version.sh" .github/release/
git add .
git commit -qm initial

check_change() {
  local image actual
  echo change >>"$1"
  git add .
  git commit -qm change
  for image in base-alpine base-ubuntu vm-base-arm64 vm-base-amd64; do
    actual=$(BEFORE=HEAD^ IMAGE=$image "$root/.github/release/select-image.sh")
    if [[ $image == "$2"* ]]; then
      [[ $actual == *image=v0.1.0-dev.* ]]
    else
      [[ -z $actual ]]
    fi
  done
}
check_change README none
check_change internal/guest/main_test.go none
check_change images/vm-base/init vm-base
check_change internal/guest/main.go vm-base
check_change images/base-alpine/BUILD.bazel base-alpine
mkdir images/base-ubuntu
check_change images/base-ubuntu/base.MODULE.bazel base-ubuntu

mkdir assets bin
export PATH="$dir/bin:$PATH"
cat >bin/oras <<'STUB'
#!/usr/bin/env bash
set -eu
case "$*" in
"pull ghcr.io/tbhb-dev/afakt-vm-base-arm64:latest")
  touch base kernel initrd
  echo arm64 >architecture
  shasum -a 256 architecture base kernel initrd >SHA256SUMS
  tar -cf arm64.tar architecture base kernel initrd SHA256SUMS
  rm architecture base kernel initrd SHA256SUMS
  ;;
"resolve --platform linux/arm64 ghcr.io/tbhb-dev/afakt-base-$BASE:latest")
  echo "$DIGEST"
  ;;
"cp --to-oci-layout ghcr.io/tbhb-dev/afakt-base-$BASE@$DIGEST oci:base")
  mkdir oci
  ;;
*) exit 1 ;;
esac
STUB
chmod +x bin/oras
export BASE DIGEST
for BASE in alpine ubuntu; do
  mkdir "$BASE"
  cd "$dir/$BASE"
  DIGEST=sha256:$(printf %s "$BASE" | shasum -a 256 | cut -d' ' -f1)
  ref=$(bash "$root/internal/adapter/outbound/vmprovider/images.sh" "$dir/assets" arm64 "${BASE/alpine/}")
  [[ $ref == "$BASE@$DIGEST" && -f base && -d oci ]]
  cd "$dir"
done
