#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Fails unless the arguments, the packages that have a gobco_test, are the
# folders under internal/domain that declare a function, and unless each folder
# that RFC 0018 gives that code, and that declares a function, has a gobco_test.

set -euo pipefail

cd "${TEST_SRCDIR}/${TEST_WORKSPACE}/internal/domain"

listed=$(printf '%s\n' "$@" | sort)
found=$(find -L . -name '*.go' ! -name '*_test.go' -exec grep -l '^func ' {} + |
  sed -e 's|^\./||' -e 's|/[^/]*$||' | sort -u)

if ! diff <(echo "${listed}") <(echo "${found}"); then
  echo "LOGIC_PACKAGES in internal/domain/BUILD.bazel (<) differs from the folders with functions (>)." >&2
  exit 1
fi

# The new places need no list: each folder has its gobco_test in its own BUILD.bazel.
cd ..
moved='^\./(modules/[^/]+/([^/]+\.go|internal/domain/.*)|platform/(bytesize|history|typeid)/.*)$'
folders=$(find -L . -name '*.go' ! -name '*_test.go' | { grep -E "${moved}" || true; } |
  xargs -r grep -l '^func ' | sed -e 's|^\./||' -e 's|/[^/]*$||' | sort -u)
missing=0
for folder in ${folders}; do
  if ! grep -q '^gobco_test(' "${folder}/BUILD.bazel"; then
    echo "internal/${folder}/BUILD.bazel needs a gobco_test (go-testing-008)." >&2
    missing=1
  fi
done
exit "${missing}"
