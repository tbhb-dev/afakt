// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

// These tests stop before the first call to a keychain. The package integration
// has the ones that need a keychain, and the sandbox around them.
package keychain //nolint:testpackage // It reads statuses, and fakes a query.

import (
	"context"
	"errors"
	"slices"
	"testing"

	keybase "github.com/keybase/go-keychain"

	"go.tbhb.dev/afakt/internal/driver/secret"
)

const invalidRecord = keybase.Error(-67701)

func TestKeychainErrors(t *testing.T) {
	t.Parallel()

	for cause, want := range map[error]error{
		nil:                                nil,
		keybase.ErrorItemNotFound:          secret.ErrNotFound,
		keybase.ErrorDuplicateItem:         secret.ErrExists,
		keybase.ErrorAuthFailed:            secret.ErrDenied,
		keybase.ErrorUserCanceled:          secret.ErrDenied,
		keybase.ErrorInteractionNotAllowed: secret.ErrDenied,
		keybase.ErrorInvalidOwnerEdit:      secret.ErrDenied,
		keybase.ErrorNotAvailable:          secret.ErrUnavailable,
		invalidRecord:                      secret.ErrUnavailable,
		errors.New("invalid result type"):  secret.ErrUnavailable, //nolint:err113 // As the library's.
	} {
		if err := failure(cause); !errors.Is(err, want) || !errors.Is(err, cause) {
			t.Errorf("failure(%v) = %v, want %v", cause, err, want)
		}
	}
}

// An item without a key would select every item of afakt.
func TestKeychainEmptyKey(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel() // So a broken guard can't reach a keychain.

	driver := New()
	_, get := driver.Get(ctx, "")

	for i, err := range []error{driver.Put(ctx, "", nil), get, driver.Delete(ctx, "")} {
		if !errors.Is(err, secret.ErrDenied) {
			t.Errorf("call %d = %v, want denied", i, err)
		}
	}
}

func TestKeychainListRetries(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		failures int
		err      error
		tries    int
		want     error
	}{
		"changing almost": {listTries - 1, invalidRecord, listTries, nil},
		"changing always": {listTries, invalidRecord, listTries, secret.ErrUnavailable},
		"another failure": {1, keybase.ErrorAuthFailed, 1, secret.ErrDenied},
	} {
		tries := 0
		keys, err := list(t.Context(), func() ([]keybase.QueryResult, error) {
			tries++
			if tries <= test.failures {
				return nil, test.err
			}

			return []keybase.QueryResult{{Account: "a"}, {Account: "b"}}, nil
		})

		if !errors.Is(err, test.want) || tries != test.tries ||
			slices.Equal(keys, []string{"a", "b"}) != (test.want == nil) {
			t.Errorf("%s: %q, %v after %d tries", name, keys, err, tries)
		}
	}
}

func TestKeychainEnded(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	// A list that went on would end with the last failure, which isn't cancelled.
	_, during := list(ctx, func() ([]keybase.QueryResult, error) {
		cancel()

		return nil, invalidRecord
	})
	_, before := New().Status(ctx)

	for _, err := range []error{during, before} {
		if !errors.Is(err, secret.ErrUnavailable) || !errors.Is(err, context.Canceled) {
			t.Errorf("%v, want unavailable and cancelled", err)
		}
	}
}
