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
mkdir -p .github/release images/{vm-base,base-alpine} internal/{guest,domain/workload} cmd/afakt-guest-init
cp "$root/.github/release/version.sh" .github/release/
git add .
git commit -qm initial

mkdir assets bin
export PATH="$dir/bin:$PATH"
export PUBLISHED=""
cat >bin/gh <<'STUB'
#!/usr/bin/env bash
set -eu
[[ $* == "api --paginate --slurp /orgs/tbhb-dev/packages/container/afakt-$IMAGE/versions" ]]
if [[ -z $PUBLISHED ]]; then
  echo '{"message":"Not Found"}'
  exit 1
fi
echo '[[{"metadata":{"container":{"tags":["v0.1.0-dev.99_abcdef0"]}}}],
        [{"metadata":{"container":{"tags":["v0.1.0-dev.9_abcdef0","latest","v0.1.0-dev.10_'"$PUBLISHED"'"]}}}]]'
STUB
chmod +x bin/gh
select_image() {
  IMAGE=$1 "$root/.github/release/select-image.sh"
}
first=$(select_image vm-base-arm64)
[[ $first == *image=v0.1.0-dev.* ]]

check_change() {
  PUBLISHED=$(git rev-parse --short HEAD)
  local image actual
  echo change >>"$1"
  git add .
  git commit -qm change
  for image in base-alpine base-ubuntu vm-base-arm64 vm-base-amd64; do
    actual=$(select_image "$image")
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
check_change images/vm-base/load-modules.sh vm-base
check_change images/vm-base/services.sh vm-base
mkdir images/kernel
check_change images/kernel/build.sh vm-base
check_change internal/guest/main.go vm-base
check_change cmd/afakt-guest-init/main_linux.go vm-base
check_change internal/domain/workload/spec.go vm-base
check_change .bazelrc vm-base
check_change go.mod vm-base
# A failed or superseded run leaves latest at the pre-change commit.
echo unrelated >>README
git commit -qam unrelated
pending=$(select_image vm-base-amd64)
[[ $pending == *image=v0.1.0-dev.* ]]
PUBLISHED=$(git rev-parse --short HEAD^)
published=$(select_image vm-base-amd64)
[[ -z $published ]]
check_change go.sum vm-base
check_change MODULE.bazel vm-base
check_change images/base-alpine/BUILD.bazel base-alpine
mkdir images/base-ubuntu
check_change images/base-ubuntu/base.MODULE.bazel base-ubuntu

cat >bin/oras <<'STUB'
#!/usr/bin/env bash
set -eu
case "$*" in
"resolve ghcr.io/tbhb-dev/afakt-vm-base-arm64:latest")
  echo "$VM_DIGEST"
  ;;
"pull ghcr.io/tbhb-dev/afakt-vm-base-arm64@$VM_DIGEST")
  echo pull >>"$LOG"
  touch base kernel initrd
  echo "${ARCH:-arm64}" >architecture
  shasum -a 256 architecture base kernel initrd >SHA256SUMS
  if [[ -n ${CORRUPT:-} ]]; then echo bad >kernel; fi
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
export BASE DIGEST VM_DIGEST LOG="$dir/pulls"
VM_DIGEST=sha256:$(printf '%064d' 1)
script=$root/internal/adapter/outbound/vmprovider/images.sh
for BASE in alpine ubuntu; do
  mkdir "$BASE"
  cd "$dir/$BASE"
  DIGEST=sha256:$(printf %s "$BASE" | shasum -a 256 | cut -d' ' -f1)
  ref=$(bash "$script" "$dir/assets" arm64 "${BASE/alpine/}")
  [[ $ref == "$BASE@$DIGEST" && -f base && -d oci ]]
  cd "$dir"
done
pulls=$(wc -l <"$LOG")
[[ $pulls -eq 1 ]]

# A truncated checksum list can still pass shasum -c. Reject and evict the
# damaged cache entry before resolving the workspace image.
mkdir incomplete
cd "$dir/incomplete"
cache="$dir/assets/arm64-${VM_DIGEST#sha256:}.tar"
tar -xf "$cache"
shasum -a 256 architecture >SHA256SUMS
tar -cf "$cache" architecture base kernel initrd SHA256SUMS
mkdir boot
cd boot
if bash "$script" "$dir/assets" arm64 ubuntu; then
  exit 1
fi
[[ -f kernel && ! -e oci && ! -e $cache ]]
cd "$dir"

for failure in checksum architecture; do
  mkdir "$failure"
  cd "$dir/$failure"
  VM_DIGEST=sha256:$(printf %s "$failure" | shasum -a 256 | cut -d' ' -f1)
  if [[ $failure == checksum ]]; then
    export CORRUPT=1
  else
    unset CORRUPT
    export ARCH=amd64
  fi
  if bash "$script" "$dir/assets" arm64 ubuntu; then
    exit 1
  fi
  [[ -f kernel && ! -e oci && ! -f $dir/assets/arm64-${VM_DIGEST#sha256:}.tar ]]
  cd "$dir"
done

# The workflow logs in, pushes both tags and prunes only with publish=true.
mkdir -p .bazel-bin/images/vm-base packs
cp "$root/.github/release/verify_vm.py" .github/release/
export GITHUB_OUTPUT="$dir/output" IMAGE=vm-base-arm64
prepare() {
  : >"$GITHUB_OUTPUT"
  "$root/.github/release/prepare-vm-base.sh" >notice
}
prepare
grep -q '^::notice::.*certificate' notice
test ! -s "$GITHUB_OUTPUT"
cat >bin/bazel <<'STUB'
#!/usr/bin/env bash
[[ $* == 'build //images/vm-base:arm64' ]]
STUB
chmod +x bin/bazel
cert=images/kernel/production.pem
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=test -keyout key -out "$cert" 2>/dev/null
openssl x509 -in "$cert" -outform DER >kernel
printf module >driver.ko
fixture() {
  for pack in docker fuse gpu; do
    printf '%s\n' driver.ko | cpio --quiet -o -H newc | gzip >"packs/$pack.cpio.gz"
  done
  sha256sum packs/* >SHA256SUMS
  printf '%s\n' ./SHA256SUMS ./packs/* | cpio --quiet -o -H newc | gzip >initrd
  tar -cf .bazel-bin/images/vm-base/arm64.tar kernel initrd
  prepare
}
fixture
grep -q '^::notice::.*signature' notice
test ! -s "$GITHUB_OUTPUT"

sign_module() {
  printf module >driver.ko
  openssl cms -sign -binary "$@" -nocerts -in driver.ko -signer "$cert" -inkey key -outform DER -out signature
  python3 - <<'PY'
from pathlib import Path
sig = Path("signature").read_bytes()
with Path("driver.ko").open("ab") as module:
    module.write(sig + b"\x00\x00\x02" + bytes(5) + len(sig).to_bytes(4, "big") + b"~Module signature appended~\n")
PY
}
# The kernel rejects CMS signed attributes even for a trusted signer.
sign_module
fixture
grep -q '^::notice::.*signature' notice
test ! -s "$GITHUB_OUTPUT"
sign_module -noattr
fixture
grep -qx publish=true "$GITHUB_OUTPUT"
# A valid signature under a different certificate must also be rejected.
cp "$cert" original.pem
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=other -keyout other -out "$cert" 2>/dev/null
openssl x509 -in "$cert" -outform DER >kernel
fixture
grep -q '^::notice::.*signature' notice
test ! -s "$GITHUB_OUTPUT"
mv original.pem "$cert"
openssl x509 -in "$cert" -outform DER >kernel
printf X | dd of=driver.ko conv=notrunc status=none
fixture
grep -q '^::notice::.*signature' notice
test ! -s "$GITHUB_OUTPUT"
