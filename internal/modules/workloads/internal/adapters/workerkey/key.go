// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerkey keeps a worker's lasting key, which proves after a restart that
// the worker is the one that joined. On macOS and Windows, the key is in the
// system's store of secrets, and on Linux in a file in the worker's folder.
package workerkey

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey/osdrivers/keyplace"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
)

// itemPrefix starts the key's name in the store. A server of the same user deletes
// its items below afakt/ that it has no record of, so the name is elsewhere.
const itemPrefix = "afakt-worker/"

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

	mu  sync.Mutex
	key crypto.Signer // Nil until it's read.
	// fresh is a new key that isn't stored yet. A write without an answer can
	// still finish later, so each try writes the same key.
	fresh secrets.Bytes
}

// New returns the keeper of the worker with this folder. A worker on Linux doesn't
// use the store.
func New(folder workerrecord.Folder, store Store) *Keeper {
	return &Keeper{
		folder: folder, store: store, inFile: keyplace.InFile(),
		mu: sync.Mutex{}, key: nil, fresh: secrets.Bytes{},
	}
}

// Format masks the whole keeper. fmt follows a pointer for a verb that doesn't
// fit it, also into a store that holds keys.
func (*Keeper) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// Key returns the stored key, or makes one and stores it. It reads the store until
// it has the key once, and then keeps it. A new key is for a worker that hasn't
// joined: after a join, a missing key is [ErrKeyLost]. A key that can't be read or
// stored is an error, and no other key or place takes over.
func (k *Keeper) Key(ctx context.Context) (crypto.Signer, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.key != nil {
		return k.key, nil
	}

	server, err := k.folder.Read()
	if err != nil && !errors.Is(err, workerrecord.ErrNoServer) {
		return nil, err
	}

	where, err := k.place()
	if err != nil {
		return nil, err
	}

	stored, err := where.read(ctx)

	switch {
	case err == nil:
		k.key, err = parse(stored)
	case !errors.Is(err, errNoKey):
		err = failed("read", err)
	case server.WorkerID != "":
		err = ErrKeyLost
	default:
		k.key, err = k.create(ctx, where)
	}

	if err != nil {
		return nil, err
	}

	k.fresh = secrets.Bytes{}

	return k.key, nil
}

// Delete deletes the key, so that [Keeper.Key] makes another one. Deleting a
// missing key succeeds.
func (k *Keeper) Delete(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	where, err := k.place()
	if err != nil {
		return err
	}

	err = where.remove(ctx)
	if err != nil {
		return failed("delete", err)
	}

	k.key, k.fresh = nil, secrets.Bytes{}

	return nil
}

// create returns a new key once it's stored.
func (k *Keeper) create(ctx context.Context, where place) (crypto.Signer, error) {
	der := k.fresh.Reveal()
	if der == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err == nil {
			der, err = x509.MarshalPKCS8PrivateKey(key)
		}

		if err != nil {
			return nil, fmt.Errorf("make the worker's lasting key: %w", err)
		}

		k.fresh = secrets.NewBytes(der)
	}

	err := where.write(ctx, der)
	if err != nil {
		return nil, failed("store", err)
	}

	return parse(der)
}

func (k *Keeper) place() (place, error) {
	if k.inFile {
		file := keyFile{k.folder}

		return place{file.read, file.write, file.remove}, nil
	}

	var none place

	id, err := k.folder.KeyID()
	if err != nil {
		return none, fmt.Errorf("name the worker's lasting key: %w", err)
	}

	named := item{k.store, itemPrefix + id}

	return place{named.read, named.write, named.remove}, nil
}

// parse reads a stored key. The errors of the decoders could tell of its content,
// so none of them goes on.
func parse(der []byte) (crypto.Signer, error) {
	decoded, err := x509.ParsePKCS8PrivateKey(der)

	key, isECDSA := decoded.(*ecdsa.PrivateKey)
	if err != nil || !isECDSA || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: it isn't a P-256 key in PKCS #8", ErrKeyBroken)
	}

	return signer{public: key.Public(), sign: key.Sign}, nil
}

// failed says what didn't work, and what a person can do about it.
func failed(doing string, err error) error {
	const desktop = " on this computer's desktop, which a worker without a desktop " +
		"session can't show. Then start the worker again"

	advice := ""

	switch {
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

// signer signs with the lasting key and never gives it out. It holds a function,
// because fmt prints what a pointer or a slice field holds.
type signer struct {
	public crypto.PublicKey
	sign   func(io.Reader, []byte, crypto.SignerOpts) ([]byte, error)
}

// Public returns the public half.
func (s signer) Public() crypto.PublicKey { return s.public }

// Sign signs digest.
func (s signer) Sign(random io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	return s.sign(random, digest, opts)
}

const mask = "[secret]"

// Format covers every verb of fmt.
func (signer) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

func (signer) String() string { return mask }

// MarshalText masks the key in structured encodings.
func (signer) MarshalText() ([]byte, error) { return []byte(mask), nil }

// LogValue implements slog.LogValuer.
func (signer) LogValue() slog.Value { return slog.StringValue(mask) }
