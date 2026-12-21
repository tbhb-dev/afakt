#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

kernel=${1:?stripped kernel image}
test -s "$kernel"
bytes=$(wc -c <"$kernel")
printf 'Firecracker ACPI/PCI kernel: %s bytes\n' "$bytes"
# The same-host Linux 7.3.9 comparison on 2026-12-21 (issue #445)
# measured approximately 9.5% growth over MP table and MMIO boot.
echo 'Reference size change from legacy boot (Linux 7.3.9): approximately +9.5%'
