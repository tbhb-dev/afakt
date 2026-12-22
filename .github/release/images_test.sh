#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

root=$PWD
dir=$(mktemp -d)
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
case_name="first image publication"
first=$(select_image vm-base-arm64)
[[ $first == *image=v0.1.0-dev.* ]]

check_change() {
  PUBLISHED=$(git rev-parse --short HEAD)
  local image actual
  echo change >>"$1"
  git add .
  git commit -qm change
  for image in base-alpine base-ubuntu vm-base-arm64 vm-base-amd64; do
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
mkdir images/kernel
check_change images/kernel/build.sh vm-base
check_change internal/guest/main.go vm-base
check_change cmd/afakt-guest-init/main_linux.go vm-base
check_change internal/domain/workload/spec.go vm-base
check_change .bazelrc all
check_change .github/release/sign-image.sh all
check_change .github/release/push-built.sh all
check_change go.mod all
# A failed or superseded run leaves latest at the pre-change commit.
case_name="pending publication"
echo unrelated >>README
git commit -qam unrelated
pending=$(select_image vm-base-amd64)
[[ $pending == *image=v0.1.0-dev.* ]]
PUBLISHED=$(git rev-parse --short HEAD^)
published=$(select_image vm-base-amd64)
[[ -z $published ]]
check_change go.sum all
check_change MODULE.bazel all
check_change MODULE.bazel.lock all
check_change .bazelversion all
mkdir -p rules cmd/af internal/{cmd/af,cmdutil,support/errs,support/testkit}
check_change rules/preset.bazelrc all
check_change cmd/af/BUILD.bazel base-
check_change internal/cmd/af/version.go base-
check_change internal/cmdutil/output.go base-
check_change internal/support/errs/doc.go base-
check_change internal/support/errs/helper_test.go none
check_change internal/support/testkit/scripts.go none
check_change cmd/af/README.md none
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
"manifest fetch --output manifest.json ghcr.io/tbhb-dev/afakt-vm-base-arm64@$VM_DIGEST")
  cp "$REGISTRY/manifest.json" manifest.json
  ;;
"pull ghcr.io/tbhb-dev/afakt-vm-base-arm64@$VM_DIGEST")
  echo pull >>"$LOG"
  cp "$REGISTRY/arm64.tar" arm64.tar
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
export BASE DIGEST VM_DIGEST LOG="$dir/pulls" REGISTRY="$dir/registry"
mkdir "$REGISTRY"
script=$root/internal/adapter/outbound/vmprovider/images.sh

make_vm_fixture() {
  (
    cd "$REGISTRY"
    local layer
    echo "${2:-arm64}" >architecture
    touch base initrd
    : >kernel
    if [[ $1 == incomplete ]]; then
      shasum -a 256 architecture >SHA256SUMS
    else
      shasum -a 256 architecture base kernel initrd >SHA256SUMS
    fi
    if [[ $1 == checksum ]]; then echo bad >kernel; fi
    tar -cf arm64.tar architecture base kernel initrd SHA256SUMS
    layer=$(shasum -a 256 arm64.tar | cut -d' ' -f1)
    printf '{"layers":[{"mediaType":"application/vnd.afakt.vm.v1.tar","digest":"sha256:%s"}]}' "$layer" >manifest.json
  )
  VM_DIGEST=sha256:$(shasum -a 256 "$REGISTRY/manifest.json" | cut -d' ' -f1)
  cache="$dir/assets/arm64-${VM_DIGEST#sha256:}.tar"
}

case_name="valid VM archive"
make_vm_fixture valid
for BASE in alpine ubuntu; do
  case_name="valid VM archive ($BASE)"
  mkdir "$BASE"
  cd "$dir/$BASE"
  DIGEST=sha256:$(printf %s "$BASE" | shasum -a 256 | cut -d' ' -f1)
  ref=$(bash "$script" "$dir/assets" arm64 "${BASE/alpine/}")
  [[ $ref == "$BASE@$DIGEST" && -f base && -d oci ]]
  cd "$dir"
done
case_name="reuse cached VM archive"
pulls=$(wc -l <"$LOG")
[[ $pulls -eq 1 ]]

expect_rejection() {
  if bash "$script" "$dir/assets" arm64 ubuntu 2>error; then
    echo "Unexpectedly accepted $case_name" >&2
    exit 1
  fi
  if ! grep -qF "$VM_DIGEST" error; then
    cat error >&2
    return 1
  fi
  [[ ! -e oci && ! -e $cache ]]
}

# Reject a changed cache entry before extracting it, even if its internal
# checksums agree with its contents.
case_name="changed cache archive and checksums"
mkdir changed
cd "$dir/changed"
tar -xf "$cache"
printf changed >kernel
shasum -a 256 architecture base kernel initrd >SHA256SUMS
tar -cf "$cache" architecture base kernel initrd SHA256SUMS
mkdir boot
cd boot
expect_rejection
[[ ! -e kernel ]]
cd "$dir"

# A truncated checksum list can still pass shasum -c. Reject and evict the
# cache entry even when it matches the registry layer digest.
case_name="incomplete checksums"
make_vm_fixture incomplete
cp "$REGISTRY/arm64.tar" "$cache"
mkdir incomplete
cd "$dir/incomplete"
expect_rejection
[[ -f kernel ]]
cd "$dir"

for failure in checksum architecture; do
  case_name="invalid VM archive ($failure)"
  mkdir "$failure"
  cd "$dir/$failure"
  if [[ $failure == checksum ]]; then
    make_vm_fixture checksum
  else
    make_vm_fixture architecture amd64
  fi
  expect_rejection
  [[ -f kernel ]]
  cd "$dir"
done

# The build job stages the modules for signing; the publish job attaches the
# signed ones and pushes only with publish=true.
mkdir -p .bazel-bin/images/vm-base packs
cp "$root/.github/release/verify_vm.py" "$root/.github/release/module_signatures.py" .github/release/
export GITHUB_OUTPUT="$dir/output" IMAGE=vm-base-arm64
prepare() {
  : >"$GITHUB_OUTPUT"
  rm -rf work signed
  "$root/.github/release/prepare-vm-base.sh" build work >notice
}
publish() {
  : >"$GITHUB_OUTPUT"
  rm -rf work/signed
  "$root/.github/release/prepare-vm-base.sh" publish work signed >notice 2>&1
}
case_name="missing signing certificate"
prepare
grep -q '^::notice::.*certificate' notice
test ! -s "$GITHUB_OUTPUT"
cat >.github/release/with-btf-tools.sh <<'STUB'
#!/usr/bin/env bash
[[ $* == "arm64 build //images/vm-base:arm64" ]]
STUB
chmod +x .github/release/with-btf-tools.sh
cert=images/kernel/production.pem
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=test -keyout key -out "$cert" 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=other -keyout other -out other.pem 2>/dev/null
openssl x509 -in "$cert" -outform DER >kernel
mkdir -p stage/lib/modules/test
printf module >stage/lib/modules/test/driver.ko
printf listing >stage/lib/modules/test/modules.dep
for pack in docker fuse gpu; do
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
for pack in docker fuse gpu; do
  printf module | cmp - "work/modules/$pack/lib/modules/test/driver.ko"
done
find work/modules -type f >staged
staged=$(wc -l <staged)
[[ $staged -eq 3 ]]

# Sign the staged modules as the signing runner would, with key $1 and cms flags.
sign() {
  local key=$1 signer=$2 pack
  shift 2
  rm -rf signed
  for pack in docker fuse gpu; do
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
python3 - signed/fuse/lib/modules/test/driver.ko <<'PY'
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
cat >bin/sleep <<'STUB'
#!/usr/bin/env bash
echo "sleep $*" >>"$CALLS"
STUB
cat >bin/oras <<'STUB'
#!/usr/bin/env bash
echo "oras $*" >>"$CALLS"
if [[ $1 == manifest ]]; then echo "$MANIFEST"; fi
STUB
cat >bin/gh <<'STUB'
#!/usr/bin/env bash
[[ $* == "api --paginate --slurp /orgs/tbhb-dev/packages/container/afakt-base-alpine/versions" ]] || exit 1
echo '[[{"metadata":{"container":{"tags":["v0.1.0-dev.99_abcdef0"]}}}],
  [{"metadata":{"container":{"tags":["latest","v0.1.0-dev.'"$NEWEST"'_abcdef0"]}}}]]'
STUB
chmod +x bin/cosign bin/oras bin/sleep
export CALLS="$dir/calls" MANIFEST FAIL_STEP FAIL_DIGEST FAIL_TIMES FAIL_ERROR NEWEST=9
index=sha256:$(printf '%064d' 1)
amd64=sha256:$(printf '%064d' 2)
arm64=sha256:$(printf '%064d' 3)
repo=ghcr.io/tbhb-dev/afakt-base-alpine
demanded="--certificate-identity https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main"
demanded+=" --certificate-oidc-issuer https://token.actions.githubusercontent.com"
sign_image() {
  : >"$CALLS"
  "$root/.github/release/sign-image.sh" "$repo" "$1" v0.1.0-dev.10_abcdef0 >notice 2>&1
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
for NEWEST in 10 11; do
  case_name="move latest from development build $NEWEST to 10"
  sign_image "$index"
  tagged=$(grep -c '^oras tag' calls || true)
  [[ $tagged == $((NEWEST == 10)) ]]
done
case_name="refuse to sign a tag"
if sign_image latest; then exit 1; fi
[[ ! -s calls ]]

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
  "$root/.github/release/push-built.sh" "$dir/layout" "$1" "$repo:v1" >notice 2>&1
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
