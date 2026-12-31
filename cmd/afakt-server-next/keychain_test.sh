#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: keychain_test.sh SHIPPED PURE
# On a Mac, the server that ships calls the keychain, and the build that tests start
# has no way to. Only the driver in cgo calls SecKeychainOpen.
set -euo pipefail

shipped=${1:?the server that ships} pure=${2:?the build for tests}
call=_SecKeychainOpen

for program in "$shipped" "$pure"; do
  [[ -s $program ]] || { echo "no program at $program" >&2 && exit 1; }
done

grep -qF "$call" "$shipped" || { echo "$shipped has no keychain driver" >&2 && exit 1; }

if grep -qF "$call" "$pure"; then
  echo "$pure can reach a keychain" >&2
  exit 1
fi
