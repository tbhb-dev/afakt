#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

pem=${1:?PEM certificate}
der=${2:?DER certificate}
# One certificate and nothing else, and the DER copy is its body byte for byte.
grep -- '-----' "$pem" | cmp - <(printf '%s\n' '-----BEGIN CERTIFICATE-----' '-----END CERTIFICATE-----')
sed '1d;$d' "$pem" | base64 -d | cmp - "$der"
