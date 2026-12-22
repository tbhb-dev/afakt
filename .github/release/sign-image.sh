#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# REPOSITORY DIGEST VERSION: sign a pushed image and each of its platform
# manifests, verify the signatures, and only then move latest to it, unless
# latest already holds a newer version.
repo=${1:?supply the OCI repository}
digest=${2:?supply the pushed digest}
version=${3:?supply the version tag}
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "::error::Not a registry digest: $digest"
  exit 1
fi
if [[ ! $version =~ ^v[0-9]+\.[0-9]+\.0-dev\.([0-9]+)_[0-9a-f]{7,40}$ ]]; then
  echo "::error::Not a development version: $version"
  exit 1
fi
count=${BASH_REMATCH[1]}
# The worker demands exactly this identity and issuer. Never derive either from the run.
identity=https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main
issuer=https://token.actions.githubusercontent.com

cosign sign --yes --recursive "$repo@$digest"
manifest=$(oras manifest fetch "$repo@$digest")
platforms=$(jq -r '.manifests // [] | .[].digest' <<<"$manifest")
for signed in "$digest" $platforms; do
  cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$repo@$signed" >/dev/null
done
# A re-run, or an older push that finished late, must not move latest back.
pages=$(gh api --paginate --slurp "/orgs/tbhb-dev/packages/container/${repo##*/}/versions")
newest=$(jq -r '
  [.[][] | .metadata.container.tags | select(index("latest")) | .[]
    | capture("^v[0-9]+[.][0-9]+[.]0-dev[.](?<count>[0-9]+)_").count | tonumber]
  | max // 0' <<<"$pages")
if ((newest > count)); then
  echo "::notice::Keeping latest at development build $newest, which is newer than $version."
  exit 0
fi
oras tag "$repo@$digest" latest
