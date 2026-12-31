#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# REPOSITORY DIGEST VERSION: sign a pushed image and each of its platform
# manifests, verify the signatures, and only then move latest (or next for a
# next-VERSION) to it, unless that tag already holds a newer version.
repo=${1:?supply the OCI repository}
digest=${2:?supply the pushed digest}
version=${3:?supply the version tag}
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "::error::Not a registry digest: $digest"
  exit 1
fi
if [[ ! $version =~ ^(next-)?v[0-9]+\.[0-9]+\.0-dev\.([0-9]+)_[0-9a-f]{7,40}$ ]]; then
  echo "::error::Not a development version: $version"
  exit 1
fi
channel=latest
[[ -z ${BASH_REMATCH[1]} ]] || channel=next
count=${BASH_REMATCH[2]}
# The worker demands exactly this identity and issuer. Never derive either from the run.
identity=https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main
issuer=https://token.actions.githubusercontent.com

# A read right after the push can miss an image or a signature that is in the registry.
# Retry only those cosign errors, for 60 seconds of pauses. Any other error fails at once.
late='no valid bundles exist in registry|no signatures found|signing .*: accessing entity: entity not found in registry, .*'
retry() {
  local pause error
  for pause in 2 4 8 16 30 last; do
    if error=$("$@" 2>&1 >/dev/null); then
      printf '%s\n' "$error" >&2
      return
    fi
    printf '%s\n' "$error" >&2
    if [[ $pause == last ]] || ! grep -qxE "Error: ($late)" <<<"$error"; then
      return 1
    fi
    sleep "$pause"
  done
}

retry cosign sign --yes --recursive "$repo@$digest"
for pause in 2 4 8 16 32 last; do
  manifest=$(oras manifest fetch "$repo@$digest") && break
  [[ $pause != last ]] || exit 1
  sleep "$pause"
done
platforms=$(jq -r '.manifests // [] | .[].digest' <<<"$manifest")
for signed in "$digest" $platforms; do
  retry cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$repo@$signed"
done
# A re-run, or an older push that finished late, must not move the tag back.
scripts=$(dirname "$0")
build=$("$scripts/latest-build.sh" "${repo##*/afakt-}" "$channel")
newest=${build%% *}
if ((${newest:-0} > count)); then
  echo "::notice::Keeping $channel at development build $newest, which is newer than $version."
  exit 0
fi
oras tag "$repo@$digest" "$channel"
