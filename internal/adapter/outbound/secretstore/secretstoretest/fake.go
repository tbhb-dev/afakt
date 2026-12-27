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

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Fake is a secrets.ValueStore in memory.
type Fake struct {
	mu       sync.Mutex
	items    map[string][]byte
	failure  error
	working  int // How many more calls work before failure counts.
	maxBytes int
}

// NewFake returns an empty store for values of at most maxBytes, or of any
// size if maxBytes is zero.
func NewFake(maxBytes int) *Fake {
	return &Fake{
		mu: sync.Mutex{}, items: map[string][]byte{}, failure: nil, working: 0, maxBytes: maxBytes,
	}
}

// Fail makes every later call fail with err, such as secret.ErrSecretStoreLocked.
func (f *Fake) Fail(err error) { f.FailAfter(0, err) }

// FailAfter lets the next calls work, as many as working says, and makes every
// later one fail with err. So an operation can fail in the middle.
func (f *Fake) FailAfter(working int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.working, f.failure = working, err
}

// Put writes a new item.
func (f *Fake) Put(_ context.Context, key string, value []byte) (<-chan struct{}, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, exists := f.items[key]
	err := f.call()

	switch {
	case err != nil:
		return nil, err
	case f.maxBytes > 0 && len(value) > f.maxBytes:
		return nil, secret.ErrSecretTooLarge
	case exists:
		return nil, secret.ErrSecretExists
	}

	f.items[key] = bytes.Clone(value)

	var settled <-chan struct{} // Nil, because this write is over.

	return settled, nil
}

// Get returns the value.
func (f *Fake) Get(_ context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	value, exists := f.items[key]
	err := f.call()

	switch {
	case err != nil:
		return nil, err
	case !exists:
		return nil, secret.ErrSecretNotFound
	}

	return bytes.Clone(value), nil
}

// Delete deletes the item.
func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	err := f.call()
	if err == nil {
		delete(f.items, key)
	}

	return err
}

// List returns the keys that start with prefix, in order.
func (f *Fake) List(_ context.Context, prefix string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	err := f.call()
	if err != nil {
		return nil, err
	}

	var keys []string

	for _, key := range slices.Sorted(maps.Keys(f.items)) {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}

	return keys, nil
}

// Status reports the size limit and the failure that Fail or FailAfter set.
func (f *Fake) Status(context.Context) (secret.StoreCapabilities, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	can := secret.StoreCapabilities{
		GuardsPrograms: false, MayPrompt: false, MaxBytes: f.maxBytes,
	}

	return can, f.call()
}

// call counts one call, and returns its failure. The caller holds mu.
func (f *Fake) call() error {
	if f.working > 0 {
		f.working--

		return nil
	}

	return f.failure
}
