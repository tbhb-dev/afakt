#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
af="$PWD/$1"

cd "$GITHUB_WORKSPACE"
"$af" pr size "$GITHUB_SHA^1" "$GITHUB_SHA"
