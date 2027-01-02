#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
cosign="$PWD/${COSIGN:?}"

# vm-images.sh reads the commit of each version from the history of the checkout, so it runs
# there. The pin file is a link into it.
repo=$(readlink -f internal/adapter/outbound/vmimage/images.txt)
repo=${repo%/internal/adapter/outbound/vmimage/images.txt}
mkdir "$TEST_TMPDIR/bin"
ln -s "$cosign" "$TEST_TMPDIR/bin/cosign"
export PATH="$TEST_TMPDIR/bin:$PATH" HOME="$TEST_TMPDIR"
cd "$repo"
ci/release/vm-images.sh check
ci/release/vm-images.sh check-hyperv
new=internal/modules/workloads/internal/adapters/vmimage
ci/release/vm-images.sh check "$new/images.txt"
ci/release/vm-images.sh check-hyperv "$new/hyperv/images.txt"
