#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
docker run --rm -i --network=none \
  ghcr.io/renovatebot/renovate:45.43.4@sha256:59e1d4f08c0251abda959ba70ccd9142e2d88fbc72b7c7d0ee065ec8373322c7 \
  bash -ec 'cd /tmp && cat > renovate.json5 && renovate-config-validator --strict --no-global renovate.json5' <renovate.json5
