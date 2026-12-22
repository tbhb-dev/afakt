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

# A read right after the push can miss a signature that is in the registry. Retry
# only those two cosign errors, for 60 seconds of pauses. Any other error fails at once.
verify() {
  local pause error
  for pause in 2 4 8 16 30 last; do
    if error=$(cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$1" 2>&1 >/dev/null); then
      printf '%s\n' "$error" >&2
      return
    fi
    printf '%s\n' "$error" >&2
    if [[ $pause == last ]] || ! grep -qxE 'Error: (no valid bundles exist in registry|no signatures found)' <<<"$error"; then
      return 1
    fi
    sleep "$pause"
  done
}

cosign sign --yes --recursive "$repo@$digest"
manifest=$(oras manifest fetch "$repo@$digest")
platforms=$(jq -r '.manifests // [] | .[].digest' <<<"$manifest")
for signed in "$digest" $platforms; do
  verify "$repo@$signed"
done
oras tag "$repo@$digest" latest
