#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
codesign --force --sign - --entitlements "$(dirname "$0")/../../images/vm-base/vz.plist" "$1"
if [ "${2:-}" != --sign-only ]; then exec "$@"; fi
