// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

// Package statetest_test runs af's state over a keychain of its own, which it makes
// in a temporary folder and deletes. It never opens another keychain.
package statetest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate/afstatetest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const password = "made-up"

// ownName puts a name of this run in front of each item's name.
type ownName struct {
	host.Store

	run string
}

func (o ownName) Put(ctx context.Context, name string, value []byte) error {
	return o.Store.Put(ctx, o.run+name, value)
}

func (o ownName) Get(ctx context.Context, name string) ([]byte, error) {
	return o.Store.Get(ctx, o.run+name)
}

func (o ownName) Delete(ctx context.Context, name string) error {
	return o.Store.Delete(ctx, o.run+name)
}

// security manages the test's keychain. Its home folder keeps the person's list of
// keychains as it is.
func security(t *testing.T, home string, args ...string) {
	t.Helper()

	// A cleanup runs after t.Context ends. The arguments are the test's own.
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "/usr/bin/security", args...)
	cmd.Env = append(os.Environ(), "HOME="+home)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("security %v: %v: %s", args, err, out)
	}
}

// newStore makes a keychain, and returns a store over it.
func newStore(t *testing.T) (ownName, string, string) {
	t.Helper()

	home := t.TempDir()
	keychain := filepath.Join(home, "test.keychain")

	err := os.MkdirAll(filepath.Join(home, "Library", "Preferences"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	security(t, home, "create-keychain", "-p", password, keychain)
	t.Cleanup(func() { security(t, home, "delete-keychain", keychain) })
	// No lock on sleep or after a time.
	security(t, home, "set-keychain-settings", keychain)

	return ownName{Store: host.NewKeychain(keychain), run: "test_" + rand.Text() + "/"},
		home, keychain
}

func TestKeychain(t *testing.T) {
	t.Parallel()

	store, _, _ := newStore(t)

	afstatetest.Run(t, afstate.New(filepath.Join(t.TempDir(), "af"), store))
}

// A locked keychain is keychain-locked, without a window, and no new key or file
// takes the key's place.
func TestLockedKeychain(t *testing.T) {
	t.Parallel()

	store, home, keychain := newStore(t)
	state := afstate.New(filepath.Join(t.TempDir(), "af"), store)
	authority := spiffetest.NewAuthority(t, "prod.example.com")
	made := 0
	signIn := func() error {
		return state.SignIn(t.Context(), false,
			func(_ context.Context, key spiffe.Key, fresh bool) (identity.LocalSignIn, error) {
				if fresh {
					made++
				}

				return afstatetest.SignIn(t, authority, key, 1), nil
			})
	}

	err := signIn()
	if err != nil {
		t.Fatal(err)
	}

	security(t, home, "lock-keychain", keychain)

	_, _, errLoad := state.Load(t.Context())
	errSignIn := signIn()

	security(t, home, "unlock-keychain", "-p", password, keychain)

	if !errors.Is(errLoad, identity.ErrKeychainLocked) ||
		!errors.Is(errSignIn, identity.ErrKeychainLocked) || made != 1 {
		t.Error(errLoad, errSignIn, made)
	}

	signedIn := signIn()
	_, _, signedOut := state.SignOut(t.Context(), nil)
	err = errors.Join(signedIn, signedOut)
	if err != nil || made != 1 {
		t.Error(err, made)
	}
}
