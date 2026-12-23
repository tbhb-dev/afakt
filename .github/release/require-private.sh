#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# PACKAGE: fail unless GitHub says that the container package is private. A
# package that doesn't exist fails too, so no push from CI ever creates one.
package=${1:?supply the package}
if ! visibility=$(gh api "/orgs/tbhb-dev/packages/container/$package" --jq .visibility) ||
  [[ $visibility != private ]]; then
  echo "::error::$package isn't a private package. Nothing was pushed."
  exit 1
fi
