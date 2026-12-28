#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless the GolangciLint action declares its resources. Neither
# Starlark nor `bazel aquery` shows an action's resource_set, so this reads
# the source of the rule.
#
# Usage: resource_set_test.sh GOLANGCI_LINT_BZL

set -euo pipefail

action=$(sed -n '/ctx\.actions\.run(/,/^    )/p' "$1")
for line in 'mnemonic = "GolangciLint",' 'resource_set = module_lint_resources if many else lint_resources,'; do
  if ! grep -qF "        $line" <<<"$action"; then
    echo "FAIL: no \`$line\` in the ctx.actions.run call of $1" >&2
    exit 1
  fi
done
