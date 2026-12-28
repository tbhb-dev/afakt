#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Passes when the reports of a golangci_lint_test hold exactly the oracle's
# findings. Generated from parity_test.sh.tpl by golangci_lint_parity_test.

set -euo pipefail

reports=(@@REPORTS@@)
oracle=@@ORACLE@@
strip=@@STRIP@@

lint_findings=$TEST_TMPDIR/lint.txt
oracle_findings=$TEST_TMPDIR/oracle.txt

sed "s|^$strip||" "${reports[@]}" | LC_ALL=C sort -u >"$lint_findings"
LC_ALL=C sort -u "$oracle" >"$oracle_findings"

count=$(grep -c "" "$oracle_findings" || true)
echo "--- oracle findings ($count) ---"
cat "$oracle_findings"

if [[ ! -s $oracle_findings ]]; then
  echo "golangci_lint_parity_test: FAIL: the oracle found nothing; the fixture must plant findings" >&2
  exit 1
fi
if grep -q '^golangci-lint did not complete' "$oracle_findings" "$lint_findings"; then
  echo "golangci_lint_parity_test: FAIL: a run did not complete" >&2
  cat "$lint_findings"
  exit 1
fi
# Not diff(1): MSYS2 does not ship it.
if [[ "$(<"$oracle_findings")" != "$(<"$lint_findings")" ]]; then
  echo "--- findings ---"
  cat "$lint_findings"
  echo "golangci_lint_parity_test: FAIL: the test's findings (+) differ from the oracle's (-)" >&2
  exit 1
fi
echo "golangci_lint_parity_test: ok: the test reports the oracle's $count findings"
