#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail
repo=${1:?supply the OCI repository}
cd images/vm-base
for image in arm64.tar amd64.tar hyperv-amd64.tar; do
  digest=$(oras push --format 'go-template={{.digest}}' "$repo" "$image:application/vnd.afakt.vm.v1.tar")
  echo "$repo@$digest"
done
