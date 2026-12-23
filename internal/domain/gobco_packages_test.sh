#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless the arguments, the packages that have a gobco_test, are the
# folders under internal/domain that declare a function.

set -euo pipefail

cd "${TEST_SRCDIR}/${TEST_WORKSPACE}/internal/domain"

listed=$(printf '%s\n' "$@" | sort)
found=$(find -L . -name '*.go' ! -name '*_test.go' -exec grep -l '^func ' {} + |
  sed -e 's|^\./||' -e 's|/[^/]*$||' | sort -u)

if ! diff <(echo "${listed}") <(echo "${found}"); then
  echo "LOGIC_PACKAGES in internal/domain/BUILD.bazel (<) differs from the folders with functions (>)." >&2
  exit 1
fi
