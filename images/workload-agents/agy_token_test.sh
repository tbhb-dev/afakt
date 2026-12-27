#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

"$1" -e '
  .token.access_token == "placeholder" and
  .token.token_type == "Bearer" and
  .token.refresh_token == "placeholder" and
  .token.expiry == "2000-01-01T00:00:00Z" and
  .auth_method == "consumer" and
  .unified == true and
  (keys | sort == ["auth_method", "token", "unified"]) and
  (.token | keys | sort == ["access_token", "expiry", "refresh_token", "token_type"])
' "$2"
