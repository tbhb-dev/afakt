// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package windows

import (
	"context"
	"errors"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

const (
	// maxValue is the most that a credential's blob holds (CRED_MAX_CREDENTIAL_BLOB_SIZE),
	// and what Status reports.
	maxValue = 2560
	// maxHead is the most that one attribute of a credential holds (CRED_MAX_VALUE_SIZE).
	// An item is longer than its value, because it repeats its key in front. So the
	// start of an item that doesn't fit in the blob goes into an attribute.
	maxHead = 256
	// owner is the user name of afakt's credentials, which tells them from others.
	owner = "afakt"
	// keys is what the target name of each of afakt's keys starts with: those of
	// secrets with "afakt/", and the server's own with "afakt-server/".
	keys = "afakt"
)

// item is what the driver reads and writes of one generic credential.
type item struct {
	target, user string
	head, blob   []byte
}

// CredentialManager is the driver of the generic credentials of the user that the
// process runs as. An item's key is its target name.
type CredentialManager struct {
	// Windows has no call that only creates, so Put holds this from its look for an
	// item until it has written. Only one server writes a deployment's keys.
	writing sync.Mutex
}

var _ secret.Driver = (*CredentialManager)(nil)

// NewCredentialManager returns the driver.
func NewCredentialManager() *CredentialManager { return new(CredentialManager) }

// Put writes data as a new item.
func (m *CredentialManager) Put(ctx context.Context, key string, data []byte) error {
	err := ended(ctx)
	if err != nil {
		return err
	}

	if len(data) > maxValue+maxHead {
		return secret.ErrTooLarge
	}

	m.writing.Lock()
	defer m.writing.Unlock()

	_, err = read(key)

	switch {
	case err == nil:
		return secret.ErrExists
	case !errors.Is(err, secret.ErrNotFound):
		return err
	}

	split := max(len(data)-maxValue, 0)

	return write(item{target: key, user: owner, head: data[:split], blob: data[split:]})
}

// Get returns the item.
func (*CredentialManager) Get(ctx context.Context, key string) ([]byte, error) {
	err := ended(ctx)
	if err != nil {
		return nil, err
	}

	found, err := read(key)
	if err != nil {
		return nil, err
	}

	return slices.Concat(found.head, found.blob), nil
}

// Delete deletes the item.
func (*CredentialManager) Delete(ctx context.Context, key string) error {
	err := ended(ctx)
	if err != nil {
		return err
	}

	return remove(key)
}

// List returns the keys of afakt's items.
func (*CredentialManager) List(ctx context.Context) ([]string, error) {
	err := ended(ctx)
	if err != nil {
		return nil, err
	}

	// The filter keeps other programs' credentials, and their values, in Windows.
	found, err := enumerate(keys + "*")

	var listed []string

	for _, one := range found {
		if one.user == owner {
			listed = append(listed, one.target)
		}
	}

	return listed, err
}

// Status reports the store's capabilities, and whether this logon has a store. A
// logon over a network has none.
func (*CredentialManager) Status(ctx context.Context) (secret.Capabilities, error) {
	can := secret.Capabilities{MayPrompt: false, MaxBytes: maxValue}

	err := ended(ctx)
	if err != nil {
		return can, err
	}

	// No key is this name, so a store that works finds nothing.
	_, err = read(keys + "/status")
	if errors.Is(err, secret.ErrNotFound) {
		err = nil
	}

	return can, err
}

// ended reports a context that ended, as the driver's failure.
func ended(ctx context.Context) error {
	if ctx.Err() != nil {
		return errors.Join(secret.ErrUnavailable, ctx.Err())
	}

	return nil
}
