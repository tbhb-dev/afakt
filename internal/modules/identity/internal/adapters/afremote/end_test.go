// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate/afstatetest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

func TestEndsLocalSignIn(t *testing.T) {
	t.Parallel()

	for _, unreadable := range []bool{false, true} {
		name := "unreachable"
		if unreadable {
			name = "unreadable"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkLocalEnd(t, unreadable)
		})
	}
}

func checkLocalEnd(t *testing.T, unreadable bool) {
	t.Helper()

	authority := spiffetest.NewAuthority(t, domain)
	folder := filepath.Join(t.TempDir(), "af")
	state := afstate.New(folder, noStore{SystemStore: nil})

	err := state.SignIn(t.Context(), true, func(
		_ context.Context, key spiffe.Key, _ bool,
	) (identity.LocalSignIn, error) {
		return afstatetest.SignIn(t, authority, key, 1), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	keyFile := filepath.Join(folder, "af.key")
	if unreadable {
		err := os.WriteFile(keyFile, []byte("broken test key"), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	called := false

	saved, remote, cleanup := state.SignOut(t.Context(), func(
		_ context.Context, _ identity.LocalSignIn, _ spiffe.Key,
	) error {
		called = true

		return identity.ErrAFNoAnswer
	})
	if called == unreadable || remote == nil || cleanup != nil || saved.ClientID == "" {
		t.Fatalf(
			"sign-out did not report remote and local results: called %v, remote %v, local %v",
			called,
			remote,
			cleanup,
		)
	}

	_, _, err = state.Load(t.Context())
	if !errors.Is(err, identity.ErrNotSignedIn) {
		t.Fatalf("local sign-in survived: %v", err)
	}

	_, err = os.Stat(keyFile)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local key survived: %v", err)
	}
}
