// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstoretest

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Fake is a port.SecretValueStore in memory.
type Fake struct {
	mu       sync.Mutex
	items    map[string][]byte
	failure  error
	maxBytes int
}

// NewFake returns an empty store for values of at most maxBytes, or of any
// size if maxBytes is zero.
func NewFake(maxBytes int) *Fake {
	return &Fake{mu: sync.Mutex{}, items: map[string][]byte{}, failure: nil, maxBytes: maxBytes}
}

// Fail makes every later call fail with err, such as port.ErrSecretStoreLocked.
func (f *Fake) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failure = err
}

// Put writes a new item.
func (f *Fake) Put(_ context.Context, key string, value []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, exists := f.items[key]

	switch {
	case f.failure != nil:
		return f.failure
	case f.maxBytes > 0 && len(value) > f.maxBytes:
		return port.ErrSecretTooLarge
	case exists:
		return port.ErrSecretExists
	}

	f.items[key] = bytes.Clone(value)

	return nil
}

// Get returns the value.
func (f *Fake) Get(_ context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	value, exists := f.items[key]

	switch {
	case f.failure != nil:
		return nil, f.failure
	case !exists:
		return nil, port.ErrSecretNotFound
	}

	return bytes.Clone(value), nil
}

// Delete deletes the item.
func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.failure == nil {
		delete(f.items, key)
	}

	return f.failure
}

// List returns the keys that start with prefix, in order.
func (f *Fake) List(_ context.Context, prefix string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.failure != nil {
		return nil, f.failure
	}

	var keys []string

	for _, key := range slices.Sorted(maps.Keys(f.items)) {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}

	return keys, nil
}

// Status reports the size limit and the failure that Fail set.
func (f *Fake) Status(context.Context) (port.SecretValueStoreCapabilities, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	can := port.SecretValueStoreCapabilities{
		GuardsPrograms: false, MayPrompt: false, MaxBytes: f.maxBytes,
	}

	return can, f.failure
}
