#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

kernel=${1:?stripped kernel image}
test -s "$kernel"
bytes=$(wc -c <"$kernel")
# Linux 7.3.9, LLVM 23.1.8, stripped vmlinux. The legacy image measured 27066328
# bytes on 2026-12-21. With ACPI, PCI and PVH, 29646808 bytes on 2026-12-22, +9.53%.
legacy=27066328
awk -v bytes="$bytes" -v legacy="$legacy" 'BEGIN {
    printf "virtio kernel: %d bytes (%+.2f%% from the %d-byte legacy image)\n", bytes, 100 * (bytes - legacy) / legacy, legacy
}'
