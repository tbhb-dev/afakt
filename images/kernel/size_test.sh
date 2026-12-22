#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

kernel=${1:?stripped kernel image}
test -s "$kernel"
bytes=$(wc -c <"$kernel")
# Linux 7.3.9, LLVM 23.1.8, stripped vmlinux. The 2026-12-21 comparison
# measured 27066328 bytes (legacy) and 29589464 bytes (ACPI/PCI), +9.32%.
legacy=27066328
awk -v bytes="$bytes" -v legacy="$legacy" 'BEGIN {
    printf "Firecracker ACPI/PCI kernel: %d bytes (%+.2f%% from the %d-byte legacy image)\n", bytes, 100 * (bytes - legacy) / legacy, legacy
}'
