#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# PACKAGE: print what CI may push to the agents' package, as a step output.
# absent: GitHub says it doesn't exist, so it gets base-alpine and no agent.
# held: it's private, and AFAKT_AGENT_IMAGE isn't true, so nothing is pushed.
# ready: it's private and the variable is true. Any other answer fails.
package=${1:?supply the package}
# gh prints the body of an error answer on standard output too.
if answer=$(gh api "/orgs/tbhb-dev/packages/container/$package"); then
  if jq -es 'length == 1 and .[0].visibility == "private"' <<<"$answer" >/dev/null; then
    if [[ ${AFAKT_AGENT_IMAGE-} == true ]]; then echo state=ready; else echo state=held; fi
    exit 0
  fi
elif jq -es 'length == 1 and .[0].status == "404"' <<<"$answer" >/dev/null; then
  echo state=absent
  exit 0
fi
echo "::error::GitHub says neither that $package is private nor that it doesn't exist. Nothing was pushed." >&2
exit 1
