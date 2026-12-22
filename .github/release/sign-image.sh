#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# REPOSITORY DIGEST: sign a pushed image and each of its platform manifests,
# verify the signatures, and only then move latest to it.
repo=${1:?supply the OCI repository}
digest=${2:?supply the pushed digest}
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "::error::Not a registry digest: $digest"
  exit 1
fi
# The worker demands exactly this identity and issuer. Never derive either from the run.
identity=https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main
issuer=https://token.actions.githubusercontent.com

cosign sign --yes --recursive "$repo@$digest"
manifest=$(oras manifest fetch "$repo@$digest")
platforms=$(jq -r '.manifests // [] | .[].digest' <<<"$manifest")
for signed in "$digest" $platforms; do
  cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$repo@$signed" >/dev/null
done
oras tag "$repo@$digest" latest
