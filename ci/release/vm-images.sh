#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# newest: print the version and both digests of the newest build that both VM
# images have, up to their latest tags, once their signatures verify.
# newest-next: the same for the next-VERSION builds up to their next tags.
# newest-next-hyperv: the version and the digest of the newest next-VERSION build
# of the Hyper-V image up to its next tag, once its signature verifies.
# check [FILE]: verify the pins in FILE by their digests, without looking up a tag.
# check-hyperv [FILE]: the same for FILE with the one pin of the Hyper-V image,
# which has a version of its own.
# All read the commit of a version from the Git history of the current folder.
repo=ghcr.io/tbhb-dev/afakt-vm-base
# What sign-image.sh demands. vm-images_test.sh keeps the two files equal.
identity=https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main
issuer=https://token.actions.githubusercontent.com

fail() {
  echo "::error::$*" >&2
  exit 1
}

# VERSION "ARCH DIGEST"...: base-images.yml signed each image at the commit that
# the version names.
verify_images() {
  local version=$1 count short commit actual pin arch digest images=""
  shift
  for pin; do
    images+="${images:+ and }$repo-${pin/ /@}"
  done
  [[ $version =~ ^(next-)?v[0-9]+\.[0-9]+\.0-dev\.([0-9]+)_([0-9a-f]{7,40})$ ]] ||
    fail "Not a development version: $version, of $images"
  count=${BASH_REMATCH[2]} short=${BASH_REMATCH[3]}
  for pin; do
    [[ ${pin#* } =~ ^sha256:[0-9a-f]{64}$ ]] ||
      fail "Not a registry digest in $images, version $version"
  done
  # A branch or tag with the name of the abbreviation would win over the commit.
  commit=$(git rev-parse --verify --quiet "${short}^{commit}") && [[ $commit == "$short"* ]] ||
    fail "No single commit $short for version $version, of $images"
  actual=$(git rev-list --count "$commit")
  [[ $actual == "$count" ]] ||
    fail "Commit $commit is build $actual and not $count: version $version, of $images"
  for pin; do
    read -r arch digest <<<"$pin"
    cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" \
      --certificate-github-workflow-sha "$commit" "$repo-$arch@$digest" >/dev/null ||
      fail "No valid signature for $repo-$arch@$digest, version $version, commit $commit"
  done
}

# CHANNEL ARCH...: print the newest build that the images of all ARCHs have.
newest() {
  local channel=$1 prefix="" arch selected version digests i pins=() files=()
  shift
  [[ $channel != next ]] || prefix="next-"
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/vm-images.XXXXXXXX")
  trap 'rm -rf "$scratch"' EXIT
  for arch; do
    files+=("$scratch/$arch")
    gh api --paginate --slurp "/orgs/tbhb-dev/packages/container/afakt-vm-base-$arch/versions?per_page=100" \
      >"$scratch/$arch" || fail "Couldn't list the versions of $repo-$arch"
  done
  # A tag is a whole version. Two builds with the same count aren't the same one.
  # shellcheck disable=SC2016 # The variables are jq's.
  selected=$(jq -nr --arg channel "$channel" --arg prefix "$prefix" --arg arches "$*" '
    def builds($image):
      # A version that arrives while gh reads the pages makes another one repeat.
      [add // [] | unique_by(.name)[] | .name as $digest | .metadata.container.tags as $tags
        | $tags[] | capture("^(?<tag>\($prefix)v[0-9]+[.][0-9]+[.]0-dev[.](?<count>[0-9]+)_[0-9a-f]{7,40})$")
        | {tag, count: (.count | tonumber), $digest, head: ($tags | index($channel) != null)}]
      | (map(select(.head).count) | max // error("no version of \($image) has the tag \($channel)")) as $cutoff
      | map(select(.count <= $cutoff and (.digest | test("^sha256:[0-9a-f]{64}$"))))
      | group_by(.tag)
      | map(if (map(.digest) | unique | length) > 1 then error("\(.[0].tag) names two digests of \($image)") end | .[0])
      | INDEX(.tag);
    ($arches | split(" ")) as $names | [inputs] as $pages
    | [range($names | length) as $i | $pages[$i] | builds($names[$i])] as $of
    | [$of[0][] | select(.tag as $tag | all($of[1:][]; has($tag)))]
    | (map(.count) | max // error("no build is in \(if ($names | length) > 1 then "both images" else "the image" end)")) as $top
    | map(select(.count == $top))
    | if length > 1 then error("two versions are build \($top)") end
    | .[0].tag as $tag | [$tag, ($of[] | .[$tag].digest)] | join(" ")' "${files[@]}" 2>&1) ||
    fail "Couldn't select a build of ${*/#/$repo-}: $selected"
  read -r version selected <<<"$selected"
  read -ra digests <<<"$selected"
  i=0
  for arch; do
    pins+=("$arch ${digests[i++]}")
  done
  verify_images "$version" "${pins[@]}"
  echo "version=$version"
  for arch in "${pins[@]}"; do
    selected=${arch%% *}
    echo "${selected//-/_}_digest=${arch#* }"
  done
}

# FILE ARCH...: FILE has one version line, one pin of each ARCH and no other,
# and the pins verify.
check() {
  local file=$1 line version="" pins=()
  local pin='^ghcr\.io/tbhb-dev/afakt-vm-base-([a-z0-9-]+)@(sha256:[0-9a-f]{64})$'
  shift
  local wanted="$*"
  [[ -f $file ]] || fail "No pin file $file"
  while IFS= read -r line || [[ -n $line ]]; do
    if [[ $line =~ ^#[[:space:]]*version: ]]; then
      [[ -z $version && $line =~ ^"# version: "([^[:space:]]+)$ ]] ||
        fail "$file needs one line '# version: VERSION', and has: $line"
      version=${BASH_REMATCH[1]}
    elif [[ -z ${line//[[:space:]]/} || $line == "#"* ]]; then
      continue
    elif [[ $line =~ $pin && " $wanted " == *" ${BASH_REMATCH[1]} "* &&
      " ${pins[*]-} " != *" ${BASH_REMATCH[1]} "* ]]; then
      pins+=("${BASH_REMATCH[1]} ${BASH_REMATCH[2]}")
    else
      fail "$file has a line that isn't the one pin of an image: $line"
    fi
  done <"$file"
  [[ -n $version && ${#pins[@]} == "$#" ]] ||
    fail "$file needs a version line and a pin for ${wanted// / and for }"
  verify_images "$version" "${pins[@]}"
}

case ${1:-} in
newest) newest latest amd64 arm64 ;;
newest-next) newest next amd64 arm64 ;;
newest-next-hyperv) newest next hyperv-amd64 ;;
check) check "${2:-internal/adapter/outbound/vmimage/images.txt}" amd64 arm64 ;;
check-hyperv) check "${2:-internal/adapter/outbound/vmimage/hyperv/images.txt}" hyperv-amd64 ;;
*)
  echo "usage: vm-images.sh newest | newest-next | newest-next-hyperv | check [FILE] | check-hyperv [FILE]" >&2
  exit 2
  ;;
esac
