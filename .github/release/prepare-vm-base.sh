#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

arch=${IMAGE##*-}
cert=images/kernel/production.pem
# Until the signing step supplies a production trust anchor, skip even the build.
if [[ ! -s $cert ]]; then
  echo "::notice::Skipping $IMAGE publication because the production module certificate is absent. Keeping latest."
  exit 0
fi
bazel build "//images/vm-base:$arch"
if ! python3 .github/release/verify_vm.py ".bazel-bin/images/vm-base/$arch.tar" "$cert"; then
  echo "::notice::Skipping $IMAGE publication because module packs failed signature verification. Keeping latest."
  exit 0
fi
echo publish=true >>"$GITHUB_OUTPUT"
