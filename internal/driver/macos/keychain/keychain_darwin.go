// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

// Package keychain keeps secret items in the user's macOS keychains.
package keychain

/*
#cgo LDFLAGS: -framework CoreFoundation -framework Security
// The file-based keychain's functions are deprecated, and nothing replaces them.
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
#include <Security/Security.h>
*/
import "C"

import (
	"context"
	"errors"
	"fmt"

	keybase "github.com/keybase/go-keychain"

	"go.tbhb.dev/afakt/internal/driver/secret"
)

const (
	service = "afakt"
	// noLegacy is the value of kSecAttrNoLegacy, which the library doesn't name.
	// As "0", it keeps an item out of the data protection keychain, which needs a
	// provisioning profile. The library drops an integer zero.
	noLegacy = "nleg"
	// listTries bounds how often List starts again.
	listTries = 20
)

// Keychain is the driver of the file-based keychains. It writes to the default
// keychain, and reads, lists and deletes in all keychains of the search list. If
// that list leaves out the default keychain, a new item can't be found.
type Keychain struct{}

var (
	_ secret.Driver = Keychain{}
	_ error         = keybase.Error(0) // errortype can't tell how it's used otherwise.
)

// New returns the driver.
func New() Keychain { return Keychain{} }

// DisablePrompts makes every keychain call of this process fail instead of
// opening a window.
func DisablePrompts() error {
	return failure(code(C.SecKeychainSetUserInteractionAllowed(0)))
}

// Put writes value as a new item that only this program may read, which is the
// default of macOS.
func (Keychain) Put(ctx context.Context, key string, value []byte) error {
	return onItem(ctx, key, func(item keybase.Item) error {
		if value == nil {
			value = []byte{} // The library leaves out nil.
		}

		item.SetLabel(key)
		item.SetData(value)

		return keybase.AddItem(item)
	})
}

// Get returns the item.
func (Keychain) Get(ctx context.Context, key string) ([]byte, error) {
	var value []byte

	err := onItem(ctx, key, func(item keybase.Item) error {
		item.SetMatchLimit(keybase.MatchLimitOne)
		item.SetReturnData(true)

		found, err := keybase.QueryItem(item)
		if err == nil && len(found) == 0 {
			err = keybase.ErrorItemNotFound
		}

		if err == nil {
			value = found[0].Data
		}

		return err
	})

	return value, err
}

// Delete deletes the item.
func (Keychain) Delete(ctx context.Context, key string) error {
	return onItem(ctx, key, keybase.DeleteItem)
}

// List returns the keys of the items, without their values. It can leave out an
// item while another program changes the keychain, so only Get shows that an item
// is missing.
func (Keychain) List(ctx context.Context) ([]string, error) {
	err := unlocked(ctx)
	if err != nil {
		return nil, err
	}

	all := newItem()
	all.SetMatchLimit(keybase.MatchLimitAll)
	all.SetReturnAttributes(true)

	return list(ctx, func() ([]keybase.QueryResult, error) { return keybase.QueryItem(all) })
}

// Status reports the keychain's capabilities and whether it's open.
func (Keychain) Status(ctx context.Context) (secret.Capabilities, error) {
	return secret.Capabilities{GuardsPrograms: true, MayPrompt: true, MaxBytes: 0}, unlocked(ctx)
}

// newItem selects afakt's items. Every call starts from it.
func newItem() keybase.Item {
	item := keybase.NewItem()
	item.SetSecClass(keybase.SecClassGenericPassword)
	item.SetService(service)
	item.SetString(noLegacy, "0")

	return item
}

// onItem runs use on the item of key. The library drops an empty key, and the
// call would then reach every item of afakt.
func onItem(ctx context.Context, key string, use func(keybase.Item) error) error {
	if key == "" {
		return fmt.Errorf("%w: a keychain item needs a key", secret.ErrDenied)
	}

	err := unlocked(ctx)
	if err != nil {
		return err
	}

	item := newItem()
	item.SetAccount(key)

	return failure(use(item))
}

// list returns the keys that query finds. An item that another program deletes
// meanwhile makes macOS report an invalid record, and a new query then works.
func list(
	ctx context.Context, query func() ([]keybase.QueryResult, error),
) ([]string, error) {
	var err error

	for range listTries {
		if ctx.Err() != nil {
			return nil, ended(ctx)
		}

		var found []keybase.QueryResult

		found, err = query()
		if err == nil {
			keys := make([]string, len(found))
			for i, item := range found {
				keys[i] = item.Account
			}

			return keys, nil
		}

		if !errors.Is(err, keybase.Error(C.errSecInvalidRecord)) {
			break
		}
	}

	return nil, failure(err)
}

// unlocked fails unless the default keychain is open and ctx goes on. macOS would
// otherwise show a window and wait.
func unlocked(ctx context.Context) error {
	if ctx.Err() != nil {
		return ended(ctx)
	}

	var state C.SecKeychainStatus

	err := code(C.SecKeychainGetStatus(0, &state))
	if err != nil {
		return fmt.Errorf("%w: default keychain: %w", secret.ErrUnavailable, err)
	}

	if state&C.kSecUnlockStateStatus == 0 {
		return secret.ErrLocked
	}

	return nil
}

func ended(ctx context.Context) error { return errors.Join(secret.ErrUnavailable, ctx.Err()) }

// code turns a status of Security.framework into the library's error.
func code(status C.OSStatus) error {
	if status == C.errSecSuccess {
		return nil
	}

	return keybase.Error(status)
}

// failure gives an error of the library the driver's kind.
func failure(err error) error {
	if err == nil {
		return nil
	}

	kind := secret.ErrUnavailable

	// The keychain is open here, so a refusal is for one item.
	switch status, _ := errors.AsType[keybase.Error](err); status {
	case keybase.ErrorItemNotFound:
		kind = secret.ErrNotFound
	case keybase.ErrorDuplicateItem:
		kind = secret.ErrExists
	case keybase.ErrorAuthFailed, keybase.ErrorUserCanceled,
		keybase.ErrorInteractionNotAllowed, keybase.ErrorInvalidOwnerEdit:
		kind = secret.ErrDenied
	}

	return fmt.Errorf("%w: %w", kind, err)
}
