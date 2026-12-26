#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

kernel=${1:?stripped kernel image}
test -s "$kernel"
bytes=$(wc -c <"$kernel")
# Measures Linux 7.3.11 with LLVM 23.1.8 and a stripped vmlinux against the legacy
# 27066328-byte image from 2026-12-21. With ACPI, PCI and PVH, Linux 7.3.9
# measured 29646808 bytes on 2026-12-22, +9.53%.
legacy=27066328
awk -v bytes="$bytes" -v legacy="$legacy" 'BEGIN {
    printf "virtio kernel: %d bytes (%+.2f%% from the %d-byte legacy image)\n", bytes, 100 * (bytes - legacy) / legacy, legacy
}'
