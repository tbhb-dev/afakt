#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Bazel builds the Go tests on macOS in pure mode, which leaves out every test
# file that needs cgo. Run those tests with cgo, and fail when one doesn't run.
# None of them starts a VM.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
names=(TestAcceptGuest TestAcceptGuestTimeout TestAuthorityDuringBoot
  TestBridgeDropsAbandonedOpens
  TestDisconnect TestDisconnectBeforeStart TestDisconnectBusyGuest TestFailedFetchManagedRetry
  TestFollow TestFollowFailsGuest TestGate TestHaltReportsTheSync
  TestKeepExit TestKeychain TestKeychainEmptyKey TestKeychainEnded TestKeychainErrors
  TestKeychainListRetries TestKeychainMissing
  TestMachineChecksScratch TestMainProcess
  TestOwnerLockIsReleased TestOwnerProtocol TestPrepareGivesReason TestRelease TestSave TestSaveOutlastsTheCommand
  TestStartRefusesSize
  TestSuperviseClosedGuest TestSuperviseEnds TestSuperviseEndsTheVM TestSuperviseNamesTheVM
  TestSupervisePausedGuest)
status=0

# A test added to a cgo file must be named above, and its target run below.
found=$(git grep -lE '^//go:build (.*[ (])?cgo' -- '*_test.go' ':!vendor' ':!third_party' |
  xargs sed -nE 's/^func (Test[A-Za-z0-9_]*)\(.*/\1/p')
for name in $found; do
  # TestMain sets up a package's tests, and `go test` reports no result for it.
  [[ $name != TestMain ]] || continue
  if [[ " ${names[*]} " != *" $name "* ]]; then
    echo "$name needs cgo and isn't expected here" >&2
    status=1
  fi
done

log=$(mktemp)
trap 'rm -f "$log"' EXIT
pattern=$(
  IFS='|'
  echo "${names[*]}"
)
"${BAZEL:-bazel}" test "$@" --@rules_go//go/config:pure=false --nocache_test_results \
  --test_output=all --test_arg=-test.v --test_arg="-test.run=^($pattern)\$" \
  //internal/adapter/outbound/vmprovider:vmprovider_test \
  //internal/adapter/outbound/vz:vz_test \
  //internal/driver/macos/keychain:keychain_test \
  //internal/driver/macos/keychain/integration:integration_test 2>&1 | tee "$log" || status=1

# `go test` exits 0 after a skip, or when a name matches no test.
if grep -q -e '--- SKIP:' "$log"; then
  echo 'a cgo test was skipped' >&2
  status=1
fi
for name in "${names[@]}"; do
  if ! grep -q -e "^--- PASS: $name " "$log"; then
    echo "$name did not pass" >&2
    status=1
  fi
done
((status == 0))
