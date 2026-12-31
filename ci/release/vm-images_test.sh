#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Checks vm-images.sh against a registry and signatures that the test controls.
# The masked commands only print fixtures, and a wrong fixture fails its case.
# shellcheck disable=SC2312
set -euo pipefail

script=$PWD/ci/release/vm-images.sh
for name in identity issuer; do
  ours=$(grep "^$name=" "$script")
  theirs=$(grep "^$name=" ci/release/sign-image.sh)
  [[ $ours == "$theirs" ]]
done

dir=$(mktemp -d "${TEST_TMPDIR:?}/vm-images.XXXXXX")
case_name=setup
trap 'status=$?; ((status == 0)) || echo "vm-images test failed: $case_name" >&2; rm -rf "$dir"' EXIT
cd "$dir"
mkdir bin registry
export PATH="$dir/bin:$PATH" DIR="$dir"
# gh answers with the pages of the image in the request. An HTTP status fails.
cat >bin/gh <<'STUB'
#!/usr/bin/env bash
set -eu
echo "$*" >>"$DIR/requests"
[[ $* =~ ^"api --paginate --slurp /orgs/tbhb-dev/packages/container/afakt-vm-base-"(amd64|arm64|hyperv-amd64)"/versions?per_page=100"$ ]]
cat "$DIR/registry/${BASH_REMATCH[1]}"
! grep -q '"status"' "$DIR/registry/${BASH_REMATCH[1]}"
STUB
# cosign verifies only what `signed` recorded, by the signer in the request.
cat >bin/cosign <<'STUB'
#!/usr/bin/env bash
set -eu
[[ $1 == verify && $2 == --certificate-identity && $4 == --certificate-oidc-issuer ]]
[[ $3 == https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main ]]
[[ $5 == https://token.actions.githubusercontent.com && $6 == --certificate-github-workflow-sha ]]
grep -qxF "$8 $7 $3" "$DIR/signatures"
STUB
chmod +x bin/gh bin/cosign

git init -q repo
cd repo
git config user.name test
git config user.email test@example.org
git config commit.gpgsign false
# commit MESSAGE: print the new commit.
commit() {
  git commit -q --allow-empty -m "$1"
  git rev-parse HEAD
}
c1=$(commit one) c2=$(commit two) c3=$(commit three)
v1=v0.1.0-dev.1_${c1:0:7} v2=v0.1.0-dev.2_${c2:0:7} v3=v0.1.0-dev.3_${c3:0:7}
# digest ARCH N: the digest of build N of the architecture.
digest() {
  local arch=64
  [[ $1 == amd64 ]] || arch=a6
  [[ $1 != hyperv-amd64 ]] || arch=b6
  printf 'sha256:%s%062d' "$arch" "$2"
}
workflows=https://github.com/tbhb-dev/afakt/.github/workflows
# signed ARCH N COMMIT [WORKFLOW]: the workflow signed that build at the commit.
signed() {
  local ref
  ref=ghcr.io/tbhb-dev/afakt-vm-base-$1@$(digest "$1" "$2")
  echo "$ref $3 $workflows/${4:-base-images.yml}@refs/heads/main" >>"$dir/signatures"
}
# version ARCH N TAG...: an entry of the version list.
version() {
  local tags
  tags=$(printf ',"%s"' "${@:3}")
  printf '{"name":"%s","metadata":{"container":{"tags":[%s]}}}' "$(digest "$1" "$2")" "${tags#,}"
}
# list ARCH PAGE...: each page is a comma-separated list of entries.
list() {
  local pages
  pages=$(printf ',[%s]' "${@:2}")
  echo "[${pages#,}]" >"$dir/registry/$1"
}
# both TAG...: each architecture has builds 1, 2 and 3, and the tags are build 3's.
both() {
  local arch
  for arch in amd64 arm64; do
    list "$arch" "$(version $arch 3 "$@")" "$(version $arch 2 "$v2"),$(version $arch 1 "$v1")"
  done
}
reset() {
  : >"$dir/signatures"
  local arch
  for arch in amd64 arm64; do
    signed $arch 1 "$c1"
    signed $arch 2 "$c2"
    signed $arch 3 "$c3"
  done
}
# selects VERSION N: newest prints this version with the digests of build N.
selects() {
  local out
  out=$("$script" newest 2>"$dir/error")
  diff -u <(printf 'version=%s\namd64_digest=%s\narm64_digest=%s\n' \
    "$1" "$(digest amd64 "$2")" "$(digest arm64 "$2")") - <<<"$out"
}
# refuses MESSAGE ARG...: the script fails with this error and prints nothing.
refuses() {
  local status=0
  "$script" "${@:2}" >"$dir/out" 2>"$dir/error" || status=$?
  if ((status != 1)) || [[ -s $dir/out ]] || ! grep -q "^::error::.*$1" "$dir/error"; then
    echo "status $status, wanted the error: $1" >&2
    cat "$dir/out" "$dir/error" >&2
    return 1
  fi
}

reset
case_name="newest across pages, with a repeated entry and several tags on one digest"
for arch in amd64 arm64; do
  list $arch "$(version $arch 2 "$v2")" \
    "$(version $arch 2 "$v2"),$(version $arch 3 latest "$v1" "$v3"),$(version $arch 9 sig)"
done
selects "$v3" 3

case_name="the highest common build at or below both latest tags"
list amd64 "$(version amd64 3 latest "$v3"),$(version amd64 2 "$v2"),$(version amd64 1 "$v1")"
list arm64 "$(version arm64 3 "$v3"),$(version arm64 2 latest "$v2"),$(version arm64 1 "$v1")"
selects "$v2" 2

case_name="a build of one architecture only"
list amd64 "$(version amd64 3 latest "$v3")"
list arm64 "$(version arm64 2 latest "$v2")"
refuses "no build is in both images" newest

case_name="two commits with one build count"
list amd64 "$(version amd64 3 latest "$v3"),$(version amd64 1 "$v1")"
list arm64 "$(version arm64 3 latest "v0.1.0-dev.3_${c2:0:7}"),$(version arm64 1 "$v1")"
selects "$v1" 1

case_name="no latest tag"
both "$v3"
refuses "no version of amd64 has the tag latest" newest

case_name="a failed request"
for status in 404 500; do
  both latest "$v3"
  echo "{\"status\":\"$status\"}" >"$dir/registry/arm64"
  refuses "list the versions of .*arm64" newest
done

both latest "$v3"
case_name="a missing signature, with a signed older build"
sed -i "/$(digest arm64 3)/d" "$dir/signatures"
refuses "No valid signature for .*arm64@$(digest arm64 3), version $v3, commit $c3" newest
case_name="a signature of another commit"
signed arm64 3 "$c2"
refuses "No valid signature for .*arm64@$(digest arm64 3)" newest
reset

# pins LINE...: write the pin file.
pins() {
  printf '%s\n' "$@" >"$dir/images.txt"
}
amd64=ghcr.io/tbhb-dev/afakt-vm-base-amd64@$(digest amd64 2)
arm64=ghcr.io/tbhb-dev/afakt-vm-base-arm64@$(digest arm64 2)
header="# version: $v2"

case_name="newest ignores next tags with a higher build count"
for arch in amd64 arm64; do
  list $arch "$(version $arch 3 next "next-$v3"),$(version $arch 2 latest "$v2")"
done
selects "$v2" 2

selects_next() {
  local out
  out=$("$script" newest-next 2>"$dir/error")
  diff -u <(printf 'version=%s\namd64_digest=%s\narm64_digest=%s\n' \
    "$1" "$(digest amd64 "$2")" "$(digest arm64 "$2")") - <<<"$out"
}
case_name="newest-next selects the highest common next pair and ignores latest"
list amd64 "$(version amd64 3 latest "$v3"),$(version amd64 2 next "next-$v2"),$(version amd64 1 "next-$v1")"
list arm64 "$(version arm64 3 next "next-$v3"),$(version arm64 2 "next-$v2"),$(version arm64 1 "next-$v1")"
selects_next "next-$v2" 2
case_name="newest-next fails without a next tag"
both latest "$v3"
refuses "no version of amd64 has the tag next" newest-next

selects_next_hyperv() {
  local out
  out=$("$script" newest-next-hyperv 2>"$dir/error")
  diff -u <(printf 'version=%s\nhyperv_amd64_digest=%s\n' "$1" "$(digest hyperv-amd64 "$2")") - <<<"$out"
}
signed hyperv-amd64 2 "$c2"
case_name="newest-next-hyperv ignores latest, the pair and a newer build above next"
# The pair's lists are still those of the case before, without a next tag.
list hyperv-amd64 "$(version hyperv-amd64 3 latest "$v3"),$(version hyperv-amd64 2 next "next-$v2")" \
  "$(version hyperv-amd64 1 "next-$v1"),$(version hyperv-amd64 4 "next-$v3")"
: >"$dir/requests"
selects_next_hyperv "next-$v2" 2
requests=$(<"$dir/requests")
[[ $requests == *afakt-vm-base-hyperv-amd64/* && $requests != *$'\n'* ]]
case_name="newest-next-hyperv fails without a next tag"
list hyperv-amd64 "$(version hyperv-amd64 3 latest "$v3")"
refuses "no version of hyperv-amd64 has the tag next" newest-next-hyperv
case_name="newest-next-hyperv refuses an unsigned build"
list hyperv-amd64 "$(version hyperv-amd64 3 next "next-$v3")"
refuses "No valid signature for .*hyperv-amd64@$(digest hyperv-amd64 3), version next-$v3" newest-next-hyperv

case_name="a signed pair, without a look at the registry"
both latest "$v3"
: >"$dir/requests"
pins "# A comment." "" "$header" "$amd64" "$arm64"
"$script" check "$dir/images.txt"
[[ ! -s $dir/requests ]]
case_name="a signed next pair passes check"
pins "# version: next-$v2" "$amd64" "$arm64"
"$script" check "$dir/images.txt"

command=check
# rejects NAME MESSAGE LINE...
rejects() {
  case_name=$1
  pins "${@:3}"
  refuses "$2" "$command" "$dir/images.txt"
}
rejects "a mixed pair" "No valid signature for .*arm64" "$header" "$amd64" "${arm64%@*}@$(digest arm64 3)"
rejects "another build's label" "No valid signature for .*amd64" "# version: $v3" "$amd64" "$arm64"
rejects "a wrong count" "is build 2 and not 7" "# version: v0.1.0-dev.7_${c2:0:7}" "$amd64" "$arm64"
rejects "an unknown commit" "No single commit" "# version: v0.1.0-dev.2_0000000" "$amd64" "$arm64"
for number in 13404 38050; do # Both commits start with 58f293c.
  printf 'tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904\nauthor T <t> 0 +0000\ncommitter T <t> 0 +0000\n\n%s\n' \
    "$number" | git hash-object -t commit -w --stdin >/dev/null
done
rejects "an ambiguous commit" "No single commit" "# version: v0.1.0-dev.1_58f293c" "$amd64" "$arm64"
git branch "${c2:0:7}" "$c1"
rejects "a branch named like the commit" "No single commit" "$header" "$amd64" "$arm64"
git branch -q -D "${c2:0:7}"
rejects "a version that isn't one" "Not a development version" "# version: latest" "$amd64" "$arm64"
rejects "no version" "needs a version line" "$amd64" "$arm64"
rejects "two versions" "needs one line" "$header" "$header" "$amd64" "$arm64"
rejects "a malformed version line" "needs one line" "#version: $v2" "$amd64" "$arm64"
rejects "no arm64 pin" "needs a version line and a pin" "$header" "$amd64"
rejects "two amd64 pins" "isn't the one pin" "$header" "$amd64" "$amd64" "$arm64"
rejects "another repository" "isn't the one pin" "$header" "$amd64" "${arm64/tbhb-dev/other}"
rejects "a short digest" "isn't the one pin" "$header" "$amd64" "${arm64%?}"
rejects "a tag beside the digest" "isn't the one pin" "$header" "$amd64" "${arm64/@/:$v2@}"
hyperv=ghcr.io/tbhb-dev/afakt-vm-base-hyperv-amd64@$(digest hyperv-amd64 2)
rejects "a Hyper-V pin beside the pair" "isn't the one pin" "$header" "$amd64" "$arm64" "$hyperv"
case_name="no pin file"
refuses "No pin file" check "$dir/absent"

command=check-hyperv
case_name="a signed Hyper-V pin"
pins "# A comment." "$header" "$hyperv"
"$script" check-hyperv "$dir/images.txt"
signed hyperv-amd64 3 "$c3" other.yml
rejects "a wrong signer" "No valid signature for .*hyperv-amd64" \
  "# version: $v3" "${hyperv%@*}@$(digest hyperv-amd64 3)"
rejects "a second pin" "isn't the one pin" "$header" "$hyperv" "$hyperv"
rejects "a pin of another image" "isn't the one pin" "$header" "$amd64"
rejects "no version of the Hyper-V image" "needs a version line" "$hyperv"
rejects "no Hyper-V pin" "needs a version line and a pin for hyperv-amd64" "$header"
echo 'vm-images: every case matched'
