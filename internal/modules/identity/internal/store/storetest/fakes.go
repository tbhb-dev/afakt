// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"maps"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// held is a lock that the server never loses.
type held struct{}

func (held) Held(context.Context) error { return nil }

func (held) Release() error { return nil }

// serverKeys stands for the module of secrets, in memory.
type serverKeys struct {
	mutex sync.Mutex
	items map[string][]byte
}

func (k *serverKeys) WriteServerKey(_ context.Context, name string, key secrets.Bytes) error {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	if _, taken := k.items[name]; taken {
		return secrets.ErrSecretExists
	}

	k.items[name] = key.Reveal()

	return nil
}

func (k *serverKeys) ReadServerKey(_ context.Context, name string) (secrets.Bytes, error) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	value, found := k.items[name]
	if !found {
		return secrets.Bytes{}, secrets.ErrSecretNotFound
	}

	return secrets.NewBytes(value), nil
}

func (k *serverKeys) DeleteServerKey(_ context.Context, name string) error {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	delete(k.items, name)

	return nil
}

func (k *serverKeys) ListServerKeys(context.Context) ([]string, error) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	return slices.Collect(maps.Keys(k.items)), nil
}
