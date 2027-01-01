#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Use the same CUE executable as the static build for live schema edits.
set -euo pipefail
export AFAKT_CUE="$PWD/$2"
exec "$1" "${@:3}"
