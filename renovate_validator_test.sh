#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
docker run --rm -i --network=none \
  ghcr.io/renovatebot/renovate:44.206.2@sha256:d515a99f5d14d1c62b792ee61339d165dd9d20ee82ca9d5379daf639050bab51 \
  bash -ec 'cd /tmp && cat > renovate.json5 && renovate-config-validator --strict --no-global renovate.json5' <renovate.json5
