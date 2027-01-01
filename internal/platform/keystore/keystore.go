// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package keystore keeps a key that lasts: one private key for ECDSA with P-256, in
// PKCS #8, under a name that the caller gives. It's an item of the system's store of
// secrets, or a private file. No key moves between the two by itself.
package keystore

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"sync"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// ErrBroken means that what's stored isn't a key of this kind.
var ErrBroken = errors.New("the stored key isn't a P-256 key in PKCS #8")

// Store is what a keeper needs of the system's store of secrets, and each
// [secret.Driver] has it. Get's error is [secret.ErrNotFound] only if there's no
// item, and Put never replaces one.
type Store interface {
	Put(ctx context.Context, name string, value []byte) error
	Get(ctx context.Context, name string) ([]byte, error)
	Delete(ctx context.Context, name string) error
}

// MustHave returns the place of a key that has to be there: if it's missing,
// [Keeper.Key] makes none, and fails with lost.
func (p Place) MustHave(lost error) Place {
	p.lost = lost

	return p
}

// Item is the key in the item of this name in the system's store.
func Item(store Store, name string) Place {
	kept := item{store, name}

	return Place{read: kept.read, write: kept.write, remove: kept.remove, lost: nil}
}

// File is the key in the file of this name in folder, which only the program's user
// can read. The writer replaces files.
func File(writer atomicfile.Writer, folder, name string) Place {
	kept := keyFile{writer, folder, name}

	return Place{read: kept.read, write: kept.write, remove: kept.remove, lost: nil}
}

// Error says what the keeper couldn't do with its key, and why.
type Error struct {
	Doing string // "make", "read", "store", or "delete".
	cause error
}

func (e *Error) Error() string { return e.Doing + " the key: " + e.cause.Error() }

// Unwrap returns why.
func (e *Error) Unwrap() error { return e.cause }

// Keeper has one key. The zero value is ready. One program at a time uses a key's
// place.
type Keeper struct {
	mu  sync.Mutex
	key spiffe.Key // The zero value until it's read.
	// fresh is a new key that isn't stored yet. A write without an answer can
	// still finish later, so each try writes the same key.
	fresh spiffe.Key
}

// Format masks the whole keeper.
func (*Keeper) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// Key returns the stored key, or makes one and stores it. It asks where for the
// key's place and reads it until it has the key once, and then keeps it. An error of
// where comes back as it is. A key that can't be read or stored is an error, and no
// other key or place takes over.
func (k *Keeper) Key(ctx context.Context, where func() (Place, error)) (spiffe.Key, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	var none spiffe.Key

	if k.key.Reveal() != nil {
		return k.key, nil
	}

	place, err := where()
	if err != nil {
		return none, err
	}

	stored, err := place.read(ctx)

	switch {
	case err == nil:
		k.key, err = parse(stored)
	case !errors.Is(err, errNoKey):
		err = &Error{Doing: "read", cause: err}
	case place.lost != nil:
		err = place.lost
	default:
		k.key, err = k.create(ctx, place)
	}

	if err != nil {
		return none, err
	}

	k.fresh = spiffe.Key{}

	return k.key, nil
}

// Delete deletes the key, so that [Keeper.Key] makes another one. Deleting a
// missing key succeeds.
func (k *Keeper) Delete(ctx context.Context, where func() (Place, error)) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	place, err := where()
	if err != nil {
		return err
	}

	err = place.remove(ctx)
	if err != nil {
		return &Error{Doing: "delete", cause: err}
	}

	k.key, k.fresh = spiffe.Key{}, spiffe.Key{}

	return nil
}

// create returns a new key once it's stored.
func (k *Keeper) create(ctx context.Context, place Place) (spiffe.Key, error) {
	var none spiffe.Key

	if k.fresh.Reveal() == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return none, &Error{Doing: "make", cause: err}
		}

		k.fresh = spiffe.NewKey(key)
	}

	der, err := x509.MarshalPKCS8PrivateKey(k.fresh.Reveal())
	if err != nil {
		return none, &Error{Doing: "make", cause: err}
	}

	err = place.write(ctx, der)
	if err != nil {
		return none, &Error{Doing: "store", cause: err}
	}

	return parse(der)
}

// parse reads a stored key. The errors of the decoders could tell of its content,
// so none of them goes on.
func parse(der []byte) (spiffe.Key, error) {
	decoded, err := x509.ParsePKCS8PrivateKey(der)

	key, isECDSA := decoded.(*ecdsa.PrivateKey)
	if err != nil || !isECDSA || key.Curve != elliptic.P256() {
		return spiffe.Key{}, ErrBroken
	}

	return spiffe.NewKey(key), nil
}

const mask = "[secret]"
