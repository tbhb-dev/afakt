#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# LAYOUT DIGEST REFERENCE: push the image the build job handed over, only if it
# is still the one that job built. DIGEST is its job output, which travels apart
# from the artifact. Both are empty when the build had nothing to publish.
layout=${1:?supply the OCI layout}
digest=${2-}
reference=${3:?supply the destination}
if [[ -z $digest && ! -e $layout/blobs ]]; then
  echo "::notice::The build handed over no image. Keeping latest."
  exit 0
fi
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ || ! -f $layout/blobs/sha256/${digest#sha256:} ]]; then
  echo "::error::The artifact and the build's digest don't match: '$digest'"
  exit 1
fi
# The index names each manifest by digest, and each manifest its config and
# layers, so blobs that all match their names are the bytes the build digested.
if ! (cd "$layout/blobs/sha256" && for blob in *; do echo "$blob  $blob"; done | sha256sum --check --strict --quiet); then
  echo "::error::A blob in the artifact changed after the build."
  exit 1
fi
oras cp --from-oci-layout "$layout@$digest" "$reference"
