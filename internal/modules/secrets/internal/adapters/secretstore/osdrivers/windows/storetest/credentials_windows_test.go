// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest_test runs the store's suite against the real Credential Manager
// of the user that runs it. A logon over a network has none, and fails here.
package storetest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/windows"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// ownStore keeps a test apart from the items of other runs and of a real server. It
// writes the suite's deployments under names of this run, and lists only those.
type ownStore struct {
	store *secretstore.Store
	run   string // in front of each deployment's ID
}

func newStore() ownStore {
	return ownStore{
		store: secretstore.New(windows.NewCredentialManager()),
		run:   "test_" + strings.ToLower(rand.Text()) + "_",
	}
}

func (s ownStore) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	return s.store.Put(ctx, s.mine(key), value)
}

func (s ownStore) Get(ctx context.Context, key string) ([]byte, error) {
	return s.store.Get(ctx, s.mine(key))
}

func (s ownStore) Delete(ctx context.Context, key string) error {
	return s.store.Delete(ctx, s.mine(key))
}

func (s ownStore) List(ctx context.Context, prefix string) ([]string, error) {
	found, err := s.store.List(ctx, "afakt/")

	var listed []string

	for _, key := range found {
		rest, ours := strings.CutPrefix(key, "afakt/"+s.run)
		if ours && strings.HasPrefix("afakt/"+rest, prefix) {
			listed = append(listed, "afakt/"+rest)
		}
	}

	return listed, err
}

func (s ownStore) Status(ctx context.Context) (secrets.StoreCapabilities, error) {
	return s.store.Status(ctx)
}

func (s ownStore) mine(key string) string {
	return strings.Replace(key, "afakt/", "afakt/"+s.run, 1)
}

func TestCredentialManager(t *testing.T) {
	t.Parallel()

	store := newStore()

	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		return secretstoretest.Fixture{Store: store, Lock: nil, Unlock: nil}
	})
}

// The store reports the blob's size as its limit, and no window.
func TestStatus(t *testing.T) {
	t.Parallel()

	can, err := newStore().Status(t.Context())
	if err != nil || can.MayPrompt || can.MaxBytes != 2560 {
		t.Fatalf("Status = %+v, %v, want 2560 bytes and no prompt", can, err)
	}
}

// Windows writes over a credential, so only the driver keeps a second writer out.
func TestOnlyOnePutWins(t *testing.T) {
	t.Parallel()

	store, key := newStore(), domain.Key("deployment", "secret", 1)

	t.Cleanup(func() {
		err := store.Delete(context.WithoutCancel(t.Context()), key)
		if err != nil {
			t.Error(err)
		}
	})

	for range 8 {
		winners := race(t, store, key)

		value, err := store.Get(t.Context(), key)
		if err != nil {
			t.Fatal(err)
		}

		if len(winners) != 1 || !slices.Equal(value, winners) {
			t.Fatalf("writers %v won, and the item is %v", winners, value)
		}

		err = store.Delete(t.Context(), key)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// race has many writers put the key at once, each with its own number as the
// value, and returns the numbers of those whose Put succeeded.
func race(t *testing.T, store ownStore, key string) []byte {
	t.Helper()

	const writers byte = 16

	var (
		wait    sync.WaitGroup
		lock    sync.Mutex
		winners []byte
		start   = make(chan struct{})
	)

	for writer := range writers {
		wait.Go(func() {
			<-start

			_, err := store.Put(t.Context(), key, []byte{writer})
			if errors.Is(err, secrets.ErrSecretExists) {
				return
			}

			if err != nil {
				t.Error(err)

				return
			}

			lock.Lock()
			defer lock.Unlock()

			winners = append(winners, writer)
		})
	}

	close(start)
	wait.Wait()

	return winners
}
