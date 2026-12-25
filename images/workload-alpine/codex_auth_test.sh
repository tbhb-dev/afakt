#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

"$1" -e '
  .auth_mode == "chatgpt" and
  .tokens.access_token == "placeholder" and
  .tokens.refresh_token == "placeholder" and
  (.tokens | has("account_id") | not) and
  .last_refresh == "2099-01-01T00:00:00Z"
' "$2"
