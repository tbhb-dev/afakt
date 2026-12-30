#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Join dead-code lists in argument order with a blank line between files.
set -euo pipefail

awk 'FNR == 1 && NR > 1 { print "" } { print }' "$@"
