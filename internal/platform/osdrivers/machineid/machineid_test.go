// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package machineid_test

import (
	"errors"
	"strings"
	"testing"
	"unicode"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/machineid"
)

const (
	testLinux   = "linux"
	testUser    = "alice"
	testMachine = "0123456789abcdef0123456789abcdef"
)

func TestDeriveAFID(t *testing.T) {
	t.Parallel()

	// Calculated outside Go with RFC 4122 UUIDv5 (namespace 8761a056-2211-5462-ae1d-e819cd363058,
	// payload "linux\x000123456789abcdef0123456789abcdef\x00alice").
	const want = "9c672662-929b-5d07-9357-4da74bbf7397"

	base, err := machineid.DeriveAFID(testLinux, testMachine, testUser)
	if err != nil || base != want {
		t.Fatalf("got (%q, %v), want (%q, nil)", base, err, want)
	}

	for name, args := range map[string][3]string{
		"different user":    {testLinux, testMachine, "bob"},
		"different machine": {testLinux, "fedcba9876543210fedcba9876543210", testUser},
		"different OS":      {"darwin", testMachine, testUser},
	} {
		other, otherErr := machineid.DeriveAFID(args[0], args[1], args[2])
		if otherErr != nil || other == base {
			t.Errorf("%s: base=%q other=%q err=%v", name, base, other, otherErr)
		}
	}
}

func TestDeriveAFIDInvalid(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][3]string{
		"empty system": {"", testMachine, testUser}, "empty id": {testLinux, "", testUser},
		"empty user": {testLinux, testMachine, ""}, "NUL system": {"s\x00x", testMachine, testUser},
		"NUL id": {testLinux, "m\x00x", testUser}, "NUL user": {testLinux, testMachine, "u\x00x"},
	} {
		got, err := machineid.DeriveAFID(args[0], args[1], args[2])
		if got != "" || !errors.Is(err, machineid.ErrInvalidInput) {
			t.Errorf("%s: got (%q, %v)", name, got, err)
		}
	}
}

// A failure leaves the computer's own IDs out of its message.
func TestIDAndAFIDStableAndIgnoreEnv(t *testing.T) {
	firstID, err := machineid.ID()
	if err != nil || firstID == "" || firstID != strings.ToLower(firstID) ||
		strings.ContainsFunc(firstID, unicode.IsSpace) {
		t.Fatalf("ID() failed, or isn't lowercase without white space (err=%v)", err)
	}

	secondID, err := machineid.ID()
	if err != nil || secondID != firstID {
		t.Fatalf("ID() failed the second time, or isn't stable (err=%v)", err)
	}

	firstAFID, err := machineid.AFID()
	if err != nil {
		t.Fatalf("AFID() failed: %v", err)
	}

	// Environment variables USER and USERNAME must not influence AFID.
	t.Setenv("USER", "spoofed-env-user")
	t.Setenv("USERNAME", "spoofed-env-user")

	after, err := machineid.AFID()
	if err != nil || after != firstAFID {
		t.Errorf("AFID() failed, or changed with USER and USERNAME (err=%v)", err)
	}
}
