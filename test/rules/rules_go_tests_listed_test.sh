#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: rules_go_tests_listed_test.sh FILE
# Fails if FILE, the output of a query, names a Go test of the rules module that
# //test/rules:rules_tests doesn't have.
set -euo pipefail

[[ -s ${1:?} ]] || exit 0
cat "$1"
echo "CI doesn't run these tests. Add the package_tests of their packages to //test/rules:rules_tests" >&2
exit 1
