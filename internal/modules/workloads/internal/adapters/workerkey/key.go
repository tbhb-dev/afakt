// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerkey keeps a worker's lasting key, which proves after a restart that
// the worker is the one that joined. On macOS and Windows, the key is in the
// system's store of secrets, and on Linux in a file in the worker's folder.
package workerkey

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/platform/keystore"
	"go.tbhb.dev/afakt/internal/platform/keystore/osdrivers/keyplace"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	// itemPrefix starts the key's name in the store. A server of the same user
	// deletes its items below afakt/ that it has no record of, so the name is
	// elsewhere.
	itemPrefix = "afakt-worker/"
	// fileName is the key's name in the worker's folder.
	fileName = "lasting.key"
)

var (
	// ErrKeyLost means that the worker has joined, and its key is gone.
	ErrKeyLost = errors.New("the worker has joined and its lasting key is gone: " +
		"it has to leave its server and join again")
	// ErrKeyBroken means that what's stored isn't a lasting key.
	ErrKeyBroken = errors.New("the worker's lasting key is broken")
)

// Store is the system's store of secrets, which the module of secrets gives a
// worker. Read's error is secrets.ErrSecretNotFound only if there's no item, and
// Write never replaces one.
type Store interface {
	Write(ctx context.Context, name string, value []byte) error
	Read(ctx context.Context, name string) ([]byte, error)
	Delete(ctx context.Context, name string) error
}

// Keeper has the lasting key of one worker. One program at a time uses a folder.
type Keeper struct {
	folder workerrecord.Folder
	store  Store
	inFile bool

	kept keystore.Keeper
}

// New returns the keeper of the worker with this folder. A worker on Linux doesn't
// use the store.
func New(folder workerrecord.Folder, store Store) *Keeper {
	return &Keeper{
		folder: folder, store: store, inFile: keyplace.InFile(), kept: keystore.Keeper{},
	}
}

// InWorkerFolder keeps the key in a file in the worker's folder also on a system
// whose keys are in its store. A person chooses it with a setting, and the keeper
// never does by itself.
func (k *Keeper) InWorkerFolder() *Keeper {
	k.inFile = true

	return k
}

// Format masks the whole keeper. fmt follows a pointer for a verb that doesn't
// fit it, also into a store that holds keys.
func (*Keeper) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// Key returns the stored key, or makes one and stores it. It reads the store until
// it has the key once, and then keeps it. A new key is for a worker that hasn't
// joined: after a join, a missing key is [ErrKeyLost]. A key that can't be read or
// stored is an error, and no other key or place takes over.
func (k *Keeper) Key(ctx context.Context) (spiffe.Key, error) {
	key, err := k.kept.Key(ctx, func() (keystore.Place, error) {
		var none keystore.Place

		server, err := k.folder.Read()
		if err != nil && !errors.Is(err, workerrecord.ErrNoServer) {
			return none, err
		}

		where, err := k.place()
		if err == nil && server.WorkerID != "" {
			where = where.MustHave(ErrKeyLost)
		}

		return where, err
	})
	if err != nil {
		return spiffe.Key{}, explain(err)
	}

	return key, nil
}

// Delete deletes the key, so that [Keeper.Key] makes another one. Deleting a
// missing key succeeds.
func (k *Keeper) Delete(ctx context.Context) error {
	err := k.kept.Delete(ctx, k.place)
	if err != nil {
		return explain(err)
	}

	return nil
}

func (k *Keeper) place() (keystore.Place, error) {
	if k.inFile {
		return keystore.File(k.folder.Writer, k.folder.Path, fileName), nil
	}

	var none keystore.Place

	id, err := k.folder.KeyID()
	if err != nil {
		return none, fmt.Errorf("name the worker's lasting key: %w", err)
	}

	return keystore.Item(items{k.store}, itemPrefix+id), nil
}

// items gives the keystore the worker's store, with the drivers' error for a
// missing item.
type items struct{ store Store }

// Put writes a new item.
func (i items) Put(ctx context.Context, name string, value []byte) error {
	return i.store.Write(ctx, name, value)
}

// Get returns the item.
func (i items) Get(ctx context.Context, name string) ([]byte, error) {
	value, err := i.store.Read(ctx, name)
	if errors.Is(err, secrets.ErrSecretNotFound) {
		return nil, secret.ErrNotFound
	}

	return value, err
}

// Delete deletes the item.
func (i items) Delete(ctx context.Context, name string) error { return i.store.Delete(ctx, name) }

// explain gives an error of the keystore the worker's words.
func explain(err error) error {
	if errors.Is(err, keystore.ErrBroken) {
		return fmt.Errorf("%w: it isn't a P-256 key in PKCS #8", ErrKeyBroken)
	}

	failure, ok := errors.AsType[*keystore.Error](err)
	if !ok {
		return err
	}

	return failed(failure.Doing, failure.Unwrap())
}

// failed says what didn't work, and what a person can do about it.
func failed(doing string, err error) error {
	const desktop = " on this computer's desktop, which a worker without a desktop " +
		"session can't show. Then start the worker again"

	advice := ""

	switch {
	case errors.Is(err, secrets.ErrNoSecretStore):
		advice = ": start the worker with --key-in-file or AFAKT_NEXT_WORKER_KEY_IN_FILE=true, " +
			"which keeps the key as a file in the worker's folder"
	case errors.Is(err, secrets.ErrSecretStoreLocked):
		advice = ": unlock the store of secrets, then start the worker again"
	case errors.Is(err, secrets.ErrSecretStoreDenied):
		advice = ": allow the worker to use its key. On a Mac, choose Always Allow in " +
			"the keychain's window" + desktop
	case errors.Is(err, secrets.ErrSecretStoreUnanswered):
		advice = ": answer the window of the store of secrets. On a Mac, choose Always " +
			"Allow in it" + desktop
	}

	return fmt.Errorf("%s the worker's lasting key: %w%s", doing, err, advice)
}

const mask = "[secret]"
