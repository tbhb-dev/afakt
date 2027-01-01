// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package host_test

import (
	"testing"

	"github.com/ebitengine/purego"
)

// checkForbidden lets macOS open windows, calls forbid, and asks macOS whether it
// still may. The setting is this process's own, and no call reaches a keychain.
func checkForbidden(t *testing.T, forbid func() error) {
	t.Helper()

	security, err := purego.Dlopen(
		"/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LAZY,
	)
	if err != nil {
		t.Fatal(err)
	}

	var (
		allow   func(uint8) int32
		allowed func(*uint8) int32
		before  uint8
		after   uint8
	)

	purego.RegisterLibFunc(&allow, security, "SecKeychainSetUserInteractionAllowed")
	purego.RegisterLibFunc(&allowed, security, "SecKeychainGetUserInteractionAllowed")

	turnedOn, readBefore := allow(1), allowed(&before)
	failure := forbid()
	readAfter := allowed(&after)

	if failure != nil || turnedOn != 0 || readBefore != 0 || readAfter != 0 {
		t.Fatal(failure, turnedOn, readBefore, readAfter)
	}

	if before != 1 || after != 0 {
		t.Errorf("windows allowed: %d before and %d after, want 1 and 0", before, after)
	}
}
