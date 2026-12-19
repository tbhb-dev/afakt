#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

src=$1
mkdir -p "$src/modules" "$src/guest-ready/dependencies.d"
echo oneshot >"$src/modules/type"
echo 'cd / /bin/sh /load-modules.sh' >"$src/modules/up"
echo oneshot >"$src/guest-ready/type"
: >"$src/guest-ready/dependencies.d/modules"
echo '/bin/grep -qx 1 /proc/sys/kernel/modules_disabled' >"$src/guest-ready/up"
