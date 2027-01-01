// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

const (
	signInA = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6a"
	signInB = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6b"
	// longestName is the longest computer's name that a database keeps.
	longestName = 63
	// pasted has the form of a signed token, which no error may repeat.
	pasted = "eyJhbGciOiJFUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln"
)

func signedIn(id string, after time.Duration) identity.AFSignIn {
	var signIn identity.AFSignIn

	signIn.ID, signIn.SignedInAt = id, noon().Add(after)
	signIn.KeySHA256, signIn.Computer = keyHash, "studio-2.local"

	return signIn
}

func (checked world) hasSignIns(t *testing.T, want ...identity.AFSignIn) {
	t.Helper()

	got, err := checked.second.ListAFSignIns(t.Context())
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ListAFSignIns() = %+v, %v, want %+v", got, err, want)
	}
}

func wantIs(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) || strings.Contains(fmt.Sprint(err), pasted) {
		t.Errorf("got %v, want %v", err, want)
	}
}

// undoneWrite writes a sign-in, and reads and lists it in a transaction of the caller,
// which then fails.
func (checked world) undoneWrite(t *testing.T, signIn identity.AFSignIn) {
	t.Helper()

	checked.undone(t, func(ctx context.Context) error {
		mustOK(t, checked.first.WriteAFSignIn(ctx, signIn))

		got, err := checked.first.ReadAFSignIn(ctx, signIn.ID)
		if got != signIn {
			t.Errorf("ReadAFSignIn() in the transaction = %+v", got)
		}

		listed, listErr := checked.first.ListAFSignIns(ctx)
		if !slices.Contains(listed, signIn) {
			t.Errorf("ListAFSignIns() in the transaction = %+v", listed)
		}

		return errors.Join(err, listErr)
	})
}

// refusesSignIns writes sign-ins that neither database may keep.
func (checked world) refusesSignIns(t *testing.T) {
	t.Helper()

	ctx := t.Context()

	for _, id := range []string{strings.ToUpper(signInB), "{" + signInB + "}", pasted} {
		wantIs(t, checked.first.WriteAFSignIn(ctx, signedIn(id, 0)), identity.ErrInvalid)
	}

	// Not hex, not lowercase, too short, and text that SQLite counts up to its NUL.
	for _, hash := range []string{
		strings.Repeat("g", len(keyHash)), strings.Repeat("A", len(keyHash)),
		keyHash[2:], keyHash + "\x00",
	} {
		signIn := signedIn(signInA, 0)
		signIn.KeySHA256 = hash
		wantIs(t, checked.first.WriteAFSignIn(ctx, signIn), identity.ErrInvalid)
	}

	signIn := signedIn(signInA, 0)
	signIn.Computer = strings.Repeat("a", longestName+1)

	err := checked.first.WriteAFSignIn(ctx, signIn)
	if err == nil {
		t.Error("a computer's name of 64 characters")
	}
}

// undone runs work in a transaction of the caller, which then fails.
func (checked world) undone(t *testing.T, work func(context.Context) error) {
	t.Helper()

	err := checked.handles[0].InTx(t.Context(), func(ctx context.Context) error {
		mustOK(t, work(ctx))

		return context.Canceled
	})
	wantIs(t, err, context.Canceled)
}

func checkAFSignIns(t *testing.T, checked world) {
	t.Helper()

	ctx := t.Context()
	records := checked.first
	first, second := signedIn(signInB, 0), signedIn(signInA, time.Hour)

	checked.undoneWrite(t, first)
	checked.hasSignIns(t)
	mustOK(t, records.WriteAFSignIn(ctx, second))
	mustOK(t, records.WriteAFSignIn(ctx, first))
	checked.hasSignIns(t, first, second)

	// The end is that of the newest certificate of this sign-in, and of no worker.
	list := listing{t, checked}
	list.add(entry("a1", "af/"+signInA, time.Hour), 0)
	list.add(entry("a2", "af/"+signInA, longer), 0)
	list.add(entry("a3", "worker/"+signInA, longer+time.Hour), 0)

	second.Computer, second.SignedInAt = "studio-3", noon().Add(longer)
	second.KeySHA256 = strings.Repeat("1", len(keyHash))
	replaced := second
	replaced.CertificateUntil = noon() // Writing ignores it.
	mustOK(t, records.WriteAFSignIn(ctx, replaced))

	second.CertificateUntil = noon().Add(longer)
	checked.hasSignIns(t, first, second)

	got, err := checked.second.ReadAFSignIn(ctx, signInA)
	if err != nil || got != second {
		t.Errorf("ReadAFSignIn() = %+v, %v", got, err)
	}

	checked.undone(t, func(ctx context.Context) error {
		_, err := records.DeleteAFSignIn(ctx, signInA)

		return err
	})

	computer, err := records.DeleteAFSignIn(ctx, signInA)
	if err != nil || computer != "studio-3" {
		t.Errorf("DeleteAFSignIn() = %q, %v", computer, err)
	}

	checked.hasSignIns(t, first)
	list.has(true, "a1", "a2", "a3") // The use case forgets the certificates.

	for _, id := range []string{signInA, strings.ToUpper(signInB), "{" + signInB + "}", pasted} {
		_, err = records.ReadAFSignIn(ctx, id)
		wantIs(t, err, identity.ErrAFSignInNotFound)

		_, err = records.DeleteAFSignIn(ctx, id)
		wantIs(t, err, identity.ErrAFSignInNotFound)
	}

	checked.refusesSignIns(t)
	checked.hasSignIns(t, first)
}
