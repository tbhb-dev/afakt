#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: smoke_mirror_test.sh FILE
# FILE, the output of a query, names the files that the Go smoke test gets. The test
# fails if one is missing that the consumer reads, or if there's one that it doesn't,
# because a change to that file would start the smoke test for nothing.
set -euo pipefail

status=0
for path in go/defs.bzl go/tests/golangci/oracle.bzl go/e2e/smoke/.golangci.yml lint/ast_grep/ast_grep_test.sh; do
  grep -q ":rules/$path\$" "${1:?}" || { echo "missing: rules/$path" >&2 && status=1; }
done
for path in go/.golangci.yml go/README.md go/tests/analysis/ go/tests/golangci/fixture/ \
  go/private/gomutants/publish_test.go lint/tests/unit/ lint/tests/test_check_lint_baselines.py \
  testdata/ agent_use/test_run.py; do
  ! grep -F ":rules/$path" "$1" >&2 || { echo "unread: rules/$path" >&2 && status=1; }
done
exit "$status"
