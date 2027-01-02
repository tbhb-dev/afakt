#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

root=$PWD
packages=$PWD/${1:?usage: images_test.sh PROGRAM_PACKAGES NEXT_PROGRAM_PACKAGES}
next_packages=$PWD/${2:?usage: images_test.sh PROGRAM_PACKAGES NEXT_PROGRAM_PACKAGES}
dir=$(mktemp -d "${TEST_TMPDIR:?}/images.XXXXXX")
case_name="repository setup"
cleanup() {
  local status=$?
  if ((status != 0)); then
    echo "Image test failed: $case_name (exit $status)" >&2
  fi
  rm -rf "$dir"
}
trap cleanup EXIT
cd "$dir"
git init -q -b main
git config user.name test
git config user.email test@example.org
git config commit.gpgsign false
mkdir -p ci/release images/{vm-base,base-alpine} internal/{guest,domain/workload} cmd/afakt-{guest-init,launch}
cp "$root/ci/release/version.sh" ci/release/
git add .
git commit -qm initial

mkdir assets bin pages
export PATH="$dir/bin:$PATH"
# gh logs the number of each page that a script asks for, and answers with
# pages/<image>/N when present, falling back to pages/N. The first GH_FAILS requests
# get a 503.
cat >bin/gh <<'STUB'
#!/usr/bin/env bash
set -eu
request=$*
prefix="api /orgs/tbhb-dev/packages/container/afakt-"
rest=${request#"$prefix"}
image=${rest%%/*}
page=${rest#"$image/versions?per_page=100&page="}
if [[ $rest == "$request" || $image == "$rest" || $page == "$rest" ]]; then
  echo "unexpected gh request: $request" >&2
  exit 1
fi
echo "$page" >>requests
asked=$(wc -l <requests)
if ((asked <= ${GH_FAILS:-0})); then
  echo "gh: No server is currently available to service your request. (HTTP 503)" >&2
  exit 1
fi
file="pages/$image/$page"
if [[ ! -e $file ]]; then
  file="pages/$page"
fi
cat "$file"
if status=$(jq -er 'objects | .status' "$file"); then
  echo "gh: Failed. (HTTP $status)" >&2
  exit 1
fi
STUB
cat >bin/sleep <<'STUB'
#!/usr/bin/env bash
echo "sleep $*" >>"$CALLS"
STUB
chmod +x bin/gh bin/sleep
export CALLS="$dir/calls"
write_pages() {
  local dest=$1 tags page=0
  shift
  for tags in "$@" ""; do
    page=$((page + 1))
    case $tags in
    "") echo '[]' ;;
    404 | 500) echo "{\"message\":\"Failed.\",\"status\":\"$tags\"}" ;;
    *)
      echo '[{"metadata":{"container":{"tags":["v0.1.0-dev.99_abcdef0"]}}},'
      echo "{\"metadata\":{\"container\":{\"tags\":[\"${tags// /\",\"}\"]}}}]"
      ;;
    esac >"$dest/$page"
  done
}
# list_versions PAGE...: list a page for each argument, then an empty one. A page has a
# build without latest, and then one with the tags in the argument. A page that is an
# HTTP status fails.
list_versions() {
  rm -rf pages/*
  write_pages pages "$@"
}
list_image_versions() {
  local image=$1
  shift
  rm -rf "pages/$image"
  mkdir -p "pages/$image"
  write_pages "pages/$image" "$@"
}
# publish_commit REVISION: latest is on the image of that commit.
publish_commit() {
  local commit
  commit=$(git rev-parse --short "$1")
  list_versions "v0.1.0-dev.9_abcdef0 latest v0.1.0-dev.10_$commit"
}
select_image() {
  IMAGE=$1 "$root/ci/release/select-image.sh"
}
case_name="first image publication"
list_versions 404
first=$(select_image vm-base-arm64)
[[ $first == *image=v0.1.0-dev.* ]]

# check_change PATH EXPECTED [IMAGE...]: a change to PATH selects the images that
# EXPECTED names, of the given ones or of all.
check_change() {
  publish_commit HEAD
  local image actual images=("${@:3}")
  ((${#images[@]})) || images=(base-alpine base-ubuntu vm-base-arm64 vm-base-amd64 vm-base-hyperv-amd64)
  mkdir -p "$(dirname "$1")"
  echo change >>"$1"
  git add .
  git commit -qm change
  for image in "${images[@]}"; do
    case_name="selection after changing $1 ($image)"
    actual=$(select_image "$image")
    if [[ $2 == all || $image == "$2"* ]]; then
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
check_change images/vm-base/containerd.toml vm-base
check_change images/vm-base/containerd-version.sh vm-base
check_change vendor.bzl vm-base
check_change third_party/vendor.sh vm-base
mkdir images/kernel
check_change images/kernel/build.sh vm-base
check_change images/kernel/erofstest/BUILD.bazel none
check_change images/kernel/hyperv-amd64.config vm-base-hyperv
# "vm-base-a" is the images for amd64 and arm64 hosts other than Hyper-V.
check_change images/kernel/virtio-amd64.config vm-base-a
check_change images/kernel/vz-arm64.config vm-base-a
check_change images/kernel/gpu-virtio.modules vm-base-a
check_change images/kernel/amd64.config vm-base
check_change internal/guest/main.go vm-base
check_change cmd/afakt-guest-init/main_linux.go vm-base
check_change cmd/afakt-launch/main_linux.go vm-base
check_change internal/domain/workload/spec.go vm-base
check_change api/guest/v1/exec.json vm-base
check_change internal/support/guestconn/tunnel.go vm-base
check_change internal/support/wire/wire.go vm-base
check_change third_party/oapi-codegen/go.mod vm-base
for package in api/guest/v1 internal/support/{guestconn,wire}; do
  check_change "$package/code_test.go" none
done
# Bazel names every package of this repository that the VM image's programs build from.
[[ -s $packages ]]
while IFS= read -r package; do
  check_change "$package/code.go" vm-base vm-base-{arm64,amd64,hyperv-amd64}
done <"$packages"
check_change .bazelrc all
check_change ci/release/sign-image.sh all
check_change ci/release/push-built.sh all
check_change go.mod all
# A failed or superseded run leaves latest at the pre-change commit.
case_name="pending publication"
echo unrelated >>README
git commit -qam unrelated
pending=$(select_image vm-base-amd64)
[[ $pending == *image=v0.1.0-dev.* ]]
publish_commit HEAD^
published=$(select_image vm-base-amd64)
[[ -z $published ]]
check_change go.sum all
check_change MODULE.bazel all
check_change MODULE.bazel.lock all
check_change .bazelversion all
mkdir -p rules cmd/af-next internal/{modules/forge/af,platform/cli,platform/testutil,support/testkit}
check_change rules/preset.bazelrc all
check_change cmd/af-next/BUILD.bazel base-
check_change internal/modules/forge/af/module.go base-
check_change internal/platform/cli/output.go base-
check_change internal/platform/cli/output_test.go none
check_change internal/support/testkit/scripts.go none
check_change cmd/af-next/README.md none
check_change images/base-alpine/BUILD.bazel base-alpine
mkdir images/base-ubuntu
check_change images/base-ubuntu/base.MODULE.bazel base-ubuntu

# Paired vm-base-amd64 and vm-base-arm64 rebuild together whenever their latest tags differ.
echo c >>images/vm-base/init
git commit -qam c
commit_c=$(git rev-parse --short HEAD)
echo a >>images/vm-base/init
git commit -qam a
commit_a=$(git rev-parse --short HEAD)
echo b >>images/vm-base/init
git commit -qam b
commit_b=$(git rev-parse --short HEAD)
echo unrelated >>README
git commit -qam unrelated
rm -rf pages/*
mkdir -p pages/{vm-base-amd64,vm-base-arm64,vm-base-hyperv-amd64}
write_raw_page() {
  local image=$1 body=$2
  rm -rf "pages/$image"
  mkdir -p "pages/$image"
  printf '%s\n' "$body" >"pages/$image/1"
  echo '[]' >"pages/$image/2"
}
expect_pair() {
  local want_amd64=$1 want_arm64=$2 actual
  for pair_image in vm-base-amd64 vm-base-arm64; do
    local want=$want_amd64
    [[ $pair_image == vm-base-arm64 ]] && want=$want_arm64
    actual=$(select_image "$pair_image")
    if [[ $want == publish ]]; then
      [[ $actual == *image=v0.1.0-dev.* ]]
    else
      [[ -z $actual ]]
    fi
  done
}
case_name="paired vm-base images match current build"
list_image_versions vm-base-amd64 "latest v0.1.0-dev.12_$commit_b"
list_image_versions vm-base-arm64 "latest v0.1.0-dev.12_$commit_b"
expect_pair skip skip

case_name="paired vm-base images ignore newer unsigned tag on one side"
write_raw_page vm-base-amd64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"v0.1.0-dev.13_abcdef0\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_b\"]}}}]"
write_raw_page vm-base-arm64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_b\"]}}}]"
expect_pair skip skip

case_name="paired vm-base images split by overlapping runs"
list_image_versions vm-base-amd64 "latest v0.1.0-dev.11_$commit_a"
list_image_versions vm-base-arm64 "latest v0.1.0-dev.12_$commit_b"
expect_pair publish publish
list_image_versions vm-base-amd64 "latest v0.1.0-dev.12_$commit_b"
list_image_versions vm-base-arm64 "latest v0.1.0-dev.11_$commit_a"
expect_pair publish publish

case_name="vm-base-hyperv-amd64 stays independent when paired vm-base images differ"
list_image_versions vm-base-hyperv-amd64 "latest v0.1.0-dev.12_$commit_b"
hyperv=$(select_image vm-base-hyperv-amd64)
[[ -z $hyperv ]]

case_name="cancelled upload followed by single-side publish"
write_raw_page vm-base-amd64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.11_$commit_a\"]}}}]"
write_raw_page vm-base-arm64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_b\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"v0.1.0-dev.11_$commit_a\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"v0.1.0-dev.10_$commit_c\"]}}}]"
expect_pair publish publish

case_name="one vm-base architecture absent (404)"
list_image_versions vm-base-amd64 404
list_image_versions vm-base-arm64 "latest v0.1.0-dev.12_$commit_b"
expect_pair publish publish
list_image_versions vm-base-amd64 "latest v0.1.0-dev.12_$commit_b"
list_image_versions vm-base-arm64 404
expect_pair publish publish

case_name="one vm-base architecture returns HTTP 500"
list_image_versions vm-base-amd64 500
list_image_versions vm-base-arm64 "latest v0.1.0-dev.12_$commit_b"
for pair_image in vm-base-amd64 vm-base-arm64; do
  if select_image "$pair_image" 2>notice; then exit 1; fi
done
list_image_versions vm-base-amd64 404
list_image_versions vm-base-arm64 500
for pair_image in vm-base-amd64 vm-base-arm64; do
  if select_image "$pair_image" 2>notice; then exit 1; fi
done

# The next images select by their own next tags: next-arm64 and next-amd64 as a
# pair, and next-hyperv-amd64 by itself.
publish_next_commit() {
  local commit
  commit=$(git rev-parse --short "$1")
  list_versions "v0.1.0-dev.9_abcdef0 next next-v0.1.0-dev.10_$commit"
}
case_name="first next image publication"
list_versions 404
first_next=$(select_image vm-base-next-arm64)
[[ $first_next == *image=next-v0.1.0-dev.* ]]
# check_next_change PATH EXPECTED: a change to PATH republishes all the next
# images, only the pair, only the Hyper-V one, or none.
check_next_change() {
  publish_next_commit HEAD
  local image actual want
  local images=(vm-base-next-arm64 vm-base-next-amd64 vm-base-next-hyperv-amd64)
  mkdir -p "$(dirname "$1")"
  echo change >>"$1"
  git add .
  git commit -qm "next change"
  for image in "${images[@]}"; do
    case_name="next selection after changing $1 ($image)"
    want=$2
    case "$want $image" in
    "pair vm-base-next-hyperv-amd64" | "hyperv vm-base-next-a"*) want=none ;;
    esac
    actual=$(select_image "$image")
    if [[ $want == none ]]; then
      [[ -z $actual ]]
    else
      [[ $actual == *image=next-v0.1.0-dev.* ]]
    fi
  done
}
[[ -s $next_packages ]]
while IFS= read -r package; do
  check_next_change "$package/code.go" all
done <"$next_packages"
check_next_change cmd/afakt-guest/BUILD.bazel all
check_next_change images/vm-base/init all
check_next_change images/kernel/amd64.config all
check_next_change images/kernel/virtio-amd64.config pair
check_next_change images/kernel/vz-arm64.config pair
check_next_change images/kernel/gpu-virtio.modules pair
check_next_change images/kernel/hyperv-amd64.config hyperv
check_next_change internal/modules/workloads/internal/store/store.go none
check_next_change cmd/afakt-guest-init/main_linux.go none
check_next_change cmd/afakt-guest-init-next/main_test.go none
case_name="next-only guest change leaves today's VM images alone"
publish_commit HEAD
echo change >>cmd/afakt-guest-init-next/main_linux.go
git add .
git commit -qm "next guest only"
for old_image in vm-base-arm64 vm-base-amd64 vm-base-hyperv-amd64; do
  actual=$(select_image "$old_image")
  [[ -z $actual ]]
done

case_name="next pair rebuilds together when tags disagree and ignores latest"
commit_next=$(git rev-parse --short HEAD)
echo unrelated >>README
git commit -qam "unrelated after next"
write_raw_page vm-base-amd64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_a\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"next\",\"next-v0.1.0-dev.11_$commit_next\"]}}}]"
write_raw_page vm-base-arm64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_a\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"next\",\"next-v0.1.0-dev.11_$commit_next\"]}}}]"
actual=$(select_image vm-base-next-amd64)
[[ -z $actual ]]
actual=$(select_image vm-base-next-arm64)
[[ -z $actual ]]
write_raw_page vm-base-arm64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.12_$commit_a\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"next\",\"next-v0.1.0-dev.12_$commit_b\"]}}}]"
actual=$(select_image vm-base-next-amd64)
[[ $actual == *image=next-v0.1.0-dev.* ]]
actual=$(select_image vm-base-next-arm64)
[[ $actual == *image=next-v0.1.0-dev.* ]]
case_name="next Hyper-V image selects by its own next tag, apart from the pair"
# The pair's tags still disagree here.
list_image_versions vm-base-hyperv-amd64 "latest v0.1.0-dev.12_$commit_a" "next next-v0.1.0-dev.11_$commit_next"
actual=$(select_image vm-base-next-hyperv-amd64)
[[ -z $actual ]]
list_image_versions vm-base-hyperv-amd64 "latest next-v0.1.0-dev.12_$commit_next" "next next-v0.1.0-dev.11_$commit_b"
actual=$(select_image vm-base-next-hyperv-amd64)
[[ $actual == *image=next-v0.1.0-dev.* ]]
# Its package has today's image before it has a next one.
list_image_versions vm-base-hyperv-amd64 "latest v0.1.0-dev.12_$commit_next"
actual=$(select_image vm-base-next-hyperv-amd64)
[[ $actual == *image=next-v0.1.0-dev.* ]]
list_image_versions vm-base-hyperv-amd64 500
if select_image vm-base-next-hyperv-amd64 2>notice; then exit 1; fi
case_name="today's images ignore a newer next tag"
write_raw_page vm-base-amd64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"next\",\"next-v0.1.0-dev.99_$commit_next\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.11_$commit_a\"]}}}]"
write_raw_page vm-base-arm64 \
  "[{\"metadata\":{\"container\":{\"tags\":[\"next\",\"next-v0.1.0-dev.99_$commit_next\"]}}},{\"metadata\":{\"container\":{\"tags\":[\"latest\",\"v0.1.0-dev.11_$commit_a\"]}}}]"
actual=$(select_image vm-base-amd64)
[[ $actual == *image=v0.1.0-dev.* ]]
actual=$(select_image vm-base-arm64)
[[ $actual == *image=v0.1.0-dev.* ]]
actual=$(select_image vm-base-next-amd64)
[[ -z $actual ]]
actual=$(select_image vm-base-next-arm64)
[[ -z $actual ]]
actual=$("$root/ci/release/latest-build.sh" vm-base-amd64)
[[ $actual == "11 $commit_a" ]]
actual=$("$root/ci/release/latest-build.sh" vm-base-amd64 next)
[[ $actual == "99 $commit_next" ]]
rm -rf pages/*

# The build job stages the modules for signing; the publish job attaches the
# signed ones and pushes only with publish=true.
mkdir -p .bazel-bin/images/vm-base packs
cp "$root/ci/release/verify_vm.py" "$root/ci/release/module_signatures.py" ci/release/
export GITHUB_OUTPUT="$dir/output" IMAGE=vm-base-arm64
prepare() {
  : >"$GITHUB_OUTPUT"
  rm -rf work signed
  "$root/ci/release/prepare-vm-base.sh" build work >notice
}
publish() {
  : >"$GITHUB_OUTPUT"
  rm -rf work/signed
  "$root/ci/release/prepare-vm-base.sh" publish work signed >notice 2>&1
}
case_name="missing signing certificate"
prepare
grep -q '^::notice::.*certificate' notice
test ! -s "$GITHUB_OUTPUT"
cat >bin/bazel <<'STUB'
#!/usr/bin/env bash
[[ $* == "build //images/vm-base:arm64" ]]
STUB
chmod +x bin/bazel
cert=images/kernel/production.pem
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=test -keyout key -out "$cert" 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=other -keyout other -out other.pem 2>/dev/null
openssl x509 -in "$cert" -outform DER >kernel
mkdir -p stage/lib/modules/test
printf module >stage/lib/modules/test/driver.ko
printf listing >stage/lib/modules/test/modules.dep
for pack in docker gpu; do
  (cd stage && find . -mindepth 1 | sort | cpio --quiet -o -H newc | gzip -9n) >"packs/$pack.cpio.gz"
done
sha256sum packs/* >SHA256SUMS
printf '%s\n' ./SHA256SUMS ./packs/* | cpio --quiet -o -H newc | gzip >initrd
mkdir outer
echo arm64 >outer/architecture
touch outer/base
cp kernel initrd outer/
(cd outer && sha256sum architecture base kernel initrd >SHA256SUMS)
tar -C outer -cf .bazel-bin/images/vm-base/arm64.tar SHA256SUMS architecture base kernel initrd
case_name="stage modules for signing"
prepare
grep -qx sign=true "$GITHUB_OUTPUT"
for pack in docker gpu; do
  printf module | cmp - "work/modules/$pack/lib/modules/test/driver.ko"
done
find work/modules -type f >staged
staged=$(wc -l <staged)
[[ $staged -eq 2 ]]

sign_packs="docker gpu"
# Sign the staged modules as the signing runner would, with key $1 and cms flags.
sign() {
  local key=$1 signer=$2 pack
  shift 2
  rm -rf signed
  for pack in $sign_packs; do
    mkdir -p "signed/$pack/lib/modules/test"
    openssl cms -sign -binary "$@" -nocerts -in "work/modules/$pack/lib/modules/test/driver.ko" \
      -signer "$signer" -inkey "$key" -outform DER -out signature
    python3 - "work/modules/$pack/lib/modules/test/driver.ko" "signed/$pack/lib/modules/test/driver.ko" <<'PY'
import sys
from pathlib import Path
sig = Path("signature").read_bytes()
body = Path(sys.argv[1]).read_bytes()
tail = b"\x00\x00\x02" + bytes(5) + len(sig).to_bytes(4, "big") + b"~Module signature appended~\n"
Path(sys.argv[2]).write_bytes(body + sig + tail)
PY
  done
}
# Nothing signed: refuse.
case_name="missing signed modules"
if publish; then exit 1; fi
grep -q 'No signed module' notice
# The kernel rejects CMS signed attributes even for a trusted signer.
case_name="CMS signed attributes"
sign key "$cert"
if publish; then exit 1; fi
grep -q '^::error::.*signature' notice
test ! -s "$GITHUB_OUTPUT"
# A valid signature under a different certificate must also be rejected.
case_name="wrong signing certificate"
sign other other.pem -noattr
if publish; then exit 1; fi
grep -q '^::error::.*signature' notice
case_name="publish signed archive"
sign key "$cert" -noattr
publish
grep -qx publish=true "$GITHUB_OUTPUT"
mkdir published
tar -C published -xf work/signed/arm64.tar
(cd published && sha256sum --strict -c SHA256SUMS >/dev/null)
tar -tf work/signed/arm64.tar >members
printf '%s\n' SHA256SUMS architecture base kernel initrd | cmp - members
cmp published/kernel kernel
# The signer may only append a signature: a changed module body is refused.
case_name="changed module body"
cp signed/docker/lib/modules/test/driver.ko good.ko
printf X | dd of=signed/docker/lib/modules/test/driver.ko conv=notrunc status=none
if publish; then exit 1; fi
grep -q 'plus one signature' notice
cp good.ko signed/docker/lib/modules/test/driver.ko
# A flipped signature byte passes the append check and fails verification.
case_name="changed signature byte"
python3 - signed/gpu/lib/modules/test/driver.ko <<'PY'
import sys
from pathlib import Path
module = Path(sys.argv[1])
data = bytearray(module.read_bytes())
data[len(b"module") + 40] ^= 1
module.write_bytes(data)
PY
if publish; then exit 1; fi
grep -q '^::error::.*signature' notice
case_name="unexpected signed files"
sign key "$cert" -noattr
printf stray >signed/docker/extra.ko
if publish; then exit 1; fi
grep -q 'Unexpected signed files' notice

# The Hyper-V image is an amd64 target with a name of its own.
export IMAGE=vm-base-hyperv-amd64
cat >bin/bazel <<'STUB'
#!/usr/bin/env bash
[[ $* == "build //images/vm-base:hyperv-amd64" ]]
STUB
mv packs/gpu.cpio.gz packs/kvm.cpio.gz
sha256sum packs/* >SHA256SUMS
printf '%s\n' ./SHA256SUMS ./packs/* | cpio --quiet -o -H newc | gzip >initrd
echo amd64 >outer/architecture
cp initrd outer/
(cd outer && sha256sum architecture base kernel initrd >SHA256SUMS)
tar -C outer -cf .bazel-bin/images/vm-base/hyperv-amd64.tar SHA256SUMS architecture base kernel initrd
case_name="publish the signed Hyper-V archive"
prepare
sign_packs="docker kvm"
sign key "$cert" -noattr
publish
grep -qx publish=true "$GITHUB_OUTPUT"
test -s work/signed/hyperv-amd64.tar
# The name of an image with the new guest programs ends with its architecture too.
case_name="verify a signed image with the new guest programs"
cp work/signed/hyperv-amd64.tar next-hyperv-amd64.tar
python3 ci/release/verify_vm.py next-hyperv-amd64.tar "$cert"

# latest moves only after the index and every platform manifest verify.
cat >bin/cosign <<'STUB'
#!/usr/bin/env bash
echo "cosign $*" >>"$CALLS"
[[ $1 == "${FAIL_STEP:-}" && ${!#} == *"${FAIL_DIGEST:-}" ]] || exit 0
# FAIL_TIMES bounds the failures; without it the step never passes.
[[ -z ${FAIL_TIMES:-} || $(grep -cxF "cosign $*" "$CALLS") -le $FAIL_TIMES ]] || exit 0
echo "Error: ${FAIL_ERROR:-failed}" >&2
exit 1
STUB
cat >bin/oras <<'STUB'
#!/usr/bin/env bash
echo "oras $*" >>"$CALLS"
[[ $1 == manifest ]] || exit 0
(($(grep -c '^oras manifest' "$CALLS") > ${MISSES:-0})) || exit 1
echo "$MANIFEST"
STUB
chmod +x bin/cosign bin/oras
export MISSES MANIFEST FAIL_STEP FAIL_DIGEST FAIL_TIMES FAIL_ERROR IMAGE=base-alpine
list_versions "latest v0.1.0-dev.9_abcdef0"
index=sha256:$(printf '%064d' 1)
amd64=sha256:$(printf '%064d' 2)
arm64=sha256:$(printf '%064d' 3)
repo=ghcr.io/tbhb-dev/afakt-base-alpine
demanded="--certificate-identity https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main"
demanded+=" --certificate-oidc-issuer https://token.actions.githubusercontent.com"
sign_image() {
  : >"$CALLS"
  "$root/ci/release/sign-image.sh" "$repo" "$1" v0.1.0-dev.10_abcdef0 >notice 2>&1
}
case_name="sign an index and its platforms before latest"
MANIFEST="{\"manifests\":[{\"digest\":\"$amd64\"},{\"digest\":\"$arm64\"}]}"
sign_image "$index"
diff -u - calls <<EXPECTED
cosign sign --yes --recursive $repo@$index
oras manifest fetch $repo@$index
cosign verify $demanded $repo@$index
cosign verify $demanded $repo@$amd64
cosign verify $demanded $repo@$arm64
oras tag $repo@$index latest
EXPECTED
case_name="sign a single manifest"
MANIFEST='{"layers":[]}'
sign_image "$index"
verified=$(grep -c '^cosign verify' calls)
[[ $verified == 1 ]]
grep -qx "oras tag $repo@$index latest" calls
MANIFEST="{\"manifests\":[{\"digest\":\"$amd64\"}]}"
for failure in "sign $index" "verify $index" "verify $amd64"; do
  case_name="keep latest after failed $failure"
  read -r FAIL_STEP FAIL_DIGEST <<<"$failure"
  if sign_image "$index"; then exit 1; fi
  if grep -q '^oras tag' calls; then exit 1; fi
done
pauses() {
  awk '$1 == "sleep" { printf "%s ", $2 }' calls
}
FAIL_STEP=verify FAIL_DIGEST=$amd64
for FAIL_ERROR in "no valid bundles exist in registry" "no signatures found"; do
  case_name="pass on the third check ($FAIL_ERROR)"
  FAIL_TIMES=2
  sign_image "$index"
  waited=$(pauses)
  [[ $waited == "2 4 " ]]
  signs=$(grep -c '^cosign sign' calls)
  [[ $signs == 1 ]]
  grep -qx "oras tag $repo@$index latest" calls

  case_name="keep latest when the check never passes ($FAIL_ERROR)"
  FAIL_TIMES=""
  if sign_image "$index"; then exit 1; fi
  waited=$(pauses)
  [[ $waited == "2 4 8 16 30 " ]]
  checks=$(grep -c "^cosign verify .*@$amd64\$" calls)
  [[ $checks == 6 ]]
  if grep -q '^oras tag' calls; then exit 1; fi
done
case_name="read the pushed manifest again when the registry misses it"
FAIL_STEP='' MISSES=1
sign_image "$index"
waited=$(pauses)
[[ $waited == "2 " ]]
MISSES=
FAIL_STEP=sign FAIL_DIGEST=$index
FAIL_ERROR="signing [$repo@$index]: accessing entity: entity not found in registry, error: GET https://ghcr.io/v2/: MANIFEST_UNKNOWN"
case_name="sign once the registry has the pushed image"
FAIL_TIMES=2
sign_image "$index"
waited=$(pauses)
[[ $waited == "2 4 " ]]
grep -qx "oras tag $repo@$index latest" calls
case_name="keep latest when the pushed image never appears"
FAIL_TIMES=""
if sign_image "$index"; then exit 1; fi
signs=$(grep -c '^cosign sign' calls)
[[ $signs == 6 ]]
if grep -qE '^(cosign verify|oras tag)' calls; then exit 1; fi
FAIL_STEP=verify FAIL_DIGEST=$amd64
case_name="fail at once on a wrong signature"
FAIL_ERROR="no matching attestations: failed to verify certificate identity"
if sign_image "$index"; then exit 1; fi
waited=$(pauses)
[[ -z $waited ]]
checks=$(grep -c "^cosign verify .*@$amd64\$" calls)
[[ $checks == 1 ]]
if grep -q '^oras tag' calls; then exit 1; fi
FAIL_STEP=""
# A re-run or a late older push signs its image and leaves latest alone.
for newest in 10 11; do
  case_name="move latest from development build $newest to 10"
  list_versions "latest v0.1.0-dev.${newest}_abcdef0"
  sign_image "$index"
  tagged=$(grep -c '^oras tag' calls || true)
  [[ $tagged == $((newest == 10)) ]]
done
# check_list SELECTED SIGNED REQUESTS PAGE...: with these pages, both scripts end as
# given and ask for no other page, so thousands of versions don't stop publishing.
check_list() {
  local selected signed=failed requests
  case_name="version list: ${*:4}"
  list_versions "${@:4}"
  : >requests
  if selected=$(select_image base-alpine 2>notice); then
    selected=${selected:+publish}
  else
    selected=failed
  fi
  [[ ${selected:-skip} == "$1" ]]
  requests=$(paste -sd ' ' requests)
  [[ $requests == "$3" ]]
  : >requests
  if sign_image "$index"; then signed=keep; fi
  if grep -q '^oras tag' calls; then signed=${signed/keep/}move; fi
  [[ $signed == "$2" ]]
  requests=$(paste -sd ' ' requests)
  [[ $requests == "$3" ]]
}
commit=$(git rev-parse --short HEAD)
other="v0.1.0-dev.98_abcdef0"
check_list skip keep "1" "latest v0.1.0-dev.11_$commit" "$other"
check_list skip keep "1 2" "$other" "latest v0.1.0-dev.11_$commit" "$other"
check_list publish move "1 2 3" "$other" "$other"
check_list publish move "1" "latest"
check_list failed failed "1 2 2 2 2 2" "$other" 500
check_list failed failed "1 2" "$other" 404
check_list failed failed "1 1 1 1 1" 500
check_list publish failed "1" 404
case_name="ask GitHub again after a 503"
list_versions "latest v0.1.0-dev.11_$commit"
: >requests
: >"$CALLS"
selected=$(GH_FAILS=2 select_image base-alpine)
[[ -z $selected ]]
requests=$(paste -sd ' ' requests)
[[ $requests == "1 1 1" ]]
waited=$(pauses)
[[ $waited == "2 4 " ]]
case_name="refuse to sign a tag"
if sign_image latest; then exit 1; fi
[[ ! -s calls ]]
case_name="sign a next image moves next and ignores a newer latest"
list_versions "latest v0.1.0-dev.99_abcdef0"
: >"$CALLS"
"$root/ci/release/sign-image.sh" "$repo" "$index" next-v0.1.0-dev.10_abcdef0 >notice 2>&1
grep -qx "oras tag $repo@$index next" calls
if grep -q "oras tag $repo@$index latest" calls; then exit 1; fi
case_name="keep a newer next tag"
list_versions "next next-v0.1.0-dev.11_abcdef0"
: >"$CALLS"
"$root/ci/release/sign-image.sh" "$repo" "$index" next-v0.1.0-dev.10_abcdef0 >notice 2>&1
if grep -q '^oras tag' calls; then exit 1; fi
case_name="signing today's image ignores a newer next tag"
list_versions "next next-v0.1.0-dev.99_abcdef0"
: >"$CALLS"
"$root/ci/release/sign-image.sh" "$repo" "$index" v0.1.0-dev.10_abcdef0 >notice 2>&1
grep -qx "oras tag $repo@$index latest" calls

# The publish job pushes only the bytes the build job digested.
mkdir -p layout/blobs/sha256
echo config >blob
config=$(sha256sum blob | cut -d' ' -f1)
cp blob "layout/blobs/sha256/$config"
printf '{"config":{"digest":"sha256:%s"}}' "$config" >blob
built=$(sha256sum blob | cut -d' ' -f1)
cp blob "layout/blobs/sha256/$built"
push_built() {
  : >"$CALLS"
  "$root/ci/release/push-built.sh" "$dir/layout" "$1" "$repo:v1" >notice 2>&1
}
case_name="push the image the build digested"
push_built "sha256:$built"
diff -u - calls <<EXPECTED
oras blob push $repo@sha256:$config $dir/layout/blobs/sha256/$config
oras manifest push $repo:v1 $dir/layout/blobs/sha256/$built
EXPECTED
for digest in "" "$index"; do
  case_name="refuse an artifact without the build's digest ('$digest')"
  if push_built "$digest"; then exit 1; fi
  [[ ! -s calls ]]
done
case_name="refuse a changed blob"
echo changed >>"layout/blobs/sha256/$built"
if push_built "sha256:$built"; then exit 1; fi
[[ ! -s calls ]]
case_name="nothing built"
rm -r layout/* # A download that matched nothing may leave the directory.
push_built ""
[[ ! -s calls ]]
