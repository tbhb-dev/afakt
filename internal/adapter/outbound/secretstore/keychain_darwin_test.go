// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

//nolint:testpackage // One test writes an item that Put can't, and reads statuses.
package secretstore

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// security manages the test's own keychain. It never gets a secret's value.
func security(t *testing.T, command string, args ...string) {
	t.Helper()

	// A cleanup runs after t.Context ends.
	out, err := exec.CommandContext(context.WithoutCancel(t.Context()), "/usr/bin/security",
		append([]string{command}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("security %s: %v: %s", command, err, out)
	}
}

// keychain makes a keychain for one test, and deletes it afterwards. The test
// gets a home folder of its own, where macOS keeps the search list and the
// default keychain, so that the person's stay as they are. Prompts are off.
func keychain(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)

	err := forbidPrompts()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(home, "test.keychain")
	security(t, "create-keychain", "-p", "made-up", path)
	t.Cleanup(func() { security(t, "delete-keychain", path) })
	security(t, "set-keychain-settings", path) // no lock on sleep or after a time

	return path
}

// One keychain for all cases shows that each one deletes its items.
func TestKeychain(t *testing.T) { //nolint:paralleltest // keychain sets HOME.
	path := keychain(t)

	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		return secretstoretest.Fixture{
			Store: NewKeychain(path),
			Lock: func(t *testing.T) {
				t.Helper()
				security(t, "lock-keychain", path)
			},
			Unlock: func(t *testing.T) {
				t.Helper()
				security(t, "unlock-keychain", "-p", "made-up", path)
			},
		}
	})
}

func TestKeychainUnanswered(t *testing.T) { //nolint:paralleltest // keychain sets HOME.
	store := NewKeychain(keychain(t))
	store.limit = 100 * time.Millisecond

	// A call that waits, as one behind a window does.
	release := make(chan struct{})
	defer close(release)

	_, err := call(t.Context(), store, func(keychainRef) (struct{}, error) {
		<-release

		return struct{}{}, nil
	})
	if !errors.Is(err, port.ErrSecretStoreLocked) {
		t.Fatalf("call = %v, want locked", err)
	}
}

func TestKeychainForeignItem(t *testing.T) { //nolint:paralleltest // keychain sets HOME.
	store := NewKeychain(keychain(t))
	key, other := port.SecretKey("deployment", "secret", 1), port.SecretKey("deployment", "secret", 2)

	// The item of one key, stored under another.
	err := store.add(t.Context(), key, []byte(other+"\x00made-up"))
	if err != nil {
		t.Fatal(err)
	}

	value, err := store.Get(t.Context(), key)
	if !errors.Is(err, port.ErrSecretStoreDenied) || value != nil {
		t.Fatalf("Get = %d bytes, %v, want denied", len(value), err)
	}
}

func TestKeychainMissing(t *testing.T) {
	t.Parallel()

	err := forbidPrompts()
	if err != nil {
		t.Fatal(err)
	}

	store := NewKeychain(filepath.Join(t.TempDir(), "absent.keychain"))

	_, err = store.Get(t.Context(), port.SecretKey("deployment", "secret", 1))
	if !errors.Is(err, port.ErrSecretStoreUnavailable) {
		t.Fatalf("Get = %v, want unavailable", err)
	}
}

func TestKeychainStatusErrors(t *testing.T) {
	t.Parallel()

	for code, want := range map[int32]error{
		0:      nil,
		-128:   port.ErrSecretStoreDenied,      // errSecUserCanceled
		-25244: port.ErrSecretStoreDenied,      // errSecInvalidOwnerEdit
		-25291: port.ErrSecretStoreUnavailable, // errSecNotAvailable
		-25293: port.ErrSecretStoreDenied,      // errSecAuthFailed
		-25299: port.ErrSecretExists,
		-25300: port.ErrSecretNotFound,
		-25308: port.ErrSecretStoreDenied, // errSecInteractionNotAllowed
	} {
		if err := status(code); !errors.Is(err, want) {
			t.Errorf("status(%d) = %v, want %v", code, err, want)
		}
	}
}
