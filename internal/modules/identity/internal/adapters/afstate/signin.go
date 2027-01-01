// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/keystore"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// errNoKey means that the place has no key yet.
var errNoKey = errors.New("no key")

// Exchange gets a sign-in from the server for this key. made says that the key is
// new, because there was none. It's an alias, so that a command, which can't import
// this package, can name the same function.
type Exchange = func(ctx context.Context, key spiffe.Key, made bool) (identity.LocalSignIn, error)

// SignIn holds the lock of the sign-in from its look for the key until signin.json is
// replaced, so that two first sign-ins make one key. In between, it calls exchange.
// wantFile asks for a key in a file.
func (s *State) SignIn(ctx context.Context, wantFile bool, exchange Exchange) error {
	lock, err := s.lock(ctx)
	if err != nil {
		return err
	}

	defer func() { _ = lock.Unlock() }()

	before, err := s.previous()
	if err != nil {
		return err
	}

	inFile, err := s.choose(ctx, before, wantFile)
	if err != nil {
		return err
	}

	key, made, err := s.findOrMake(ctx, inFile)
	if err != nil {
		return err
	}

	signIn, err := exchange(ctx, key, made)
	if err != nil {
		return err
	}

	signIn.KeyInFile = inFile

	return s.replace(before, signIn, key)
}

// Revoke asks the server to end an active sign-in before its local key is deleted.
type Revoke = func(context.Context, identity.LocalSignIn, spiffe.Key) error

// SignOut tries revocation under the same lock that protects local cleanup.
// It returns the earlier record, why revocation couldn't be confirmed, and the cleanup error.
func (s *State) SignOut(ctx context.Context, revoke Revoke) (identity.LocalSignIn, error, error) {
	var none identity.LocalSignIn

	lock, err := s.lock(ctx)
	if err != nil {
		return none, nil, err
	}

	defer func() { _ = lock.Unlock() }()

	before, readErr := s.read()

	var remote error
	if readErr != nil && !errors.Is(readErr, identity.ErrNotSignedIn) {
		remote = identity.ErrBrokenSignIn
	}

	inFile, err := s.choose(ctx, before, false)
	if err != nil {
		return before.LocalSignIn, remote, err
	}

	if revoke != nil && before.Address != "" {
		key, err := s.lookKey(ctx, inFile, identity.ErrKeyUnreadable)
		if err == nil {
			err = revoke(ctx, before.LocalSignIn, key)
		}

		remote = err
	}

	return before.LocalSignIn, remote, s.remove(context.WithoutCancel(ctx), inFile)
}

func (s *State) remove(ctx context.Context, inFile bool) error {
	for _, file := range []string{recordName, storeName} {
		err := os.Remove(s.path(file))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("delete the saved sign-in: %w", err)
		}
	}

	var (
		keeper keystore.Keeper
		name   string
	)

	err := keeper.Delete(ctx, func() (keystore.Place, error) {
		place, called, err := s.place(inFile)
		name = called

		return place, err
	})
	if err != nil {
		return fmt.Errorf("delete %s by hand: %w", name, explain(inFile, name, err))
	}

	return nil
}

// lock makes the private folder and its lock, and waits for the lock until ctx ends.
func (s *State) lock(ctx context.Context) (*files.Lock, error) {
	err := s.outsideWorkload()
	if err != nil {
		return nil, err
	}

	const private = 0o700

	path := s.path(lockName)

	err = os.MkdirAll(filepath.Dir(s.folder), private)
	if err == nil {
		err = files.OwnedDir(s.folder)
	}

	if err == nil {
		err = atomicfile.Create(path)
	}

	if err != nil {
		return nil, fmt.Errorf("prepare the folder of af: %w", err)
	}

	lock, err := files.WaitLock(ctx, path, files.Exclusive)
	if err != nil {
		return nil, fmt.Errorf("wait for %s: %w", path, err)
	}

	return lock, nil
}

// previous returns the sign-in before a change. It's empty without one, and for a
// broken one, which a new sign-in replaces.
func (s *State) previous() (record, error) {
	saved, err := s.read()
	if errors.Is(err, identity.ErrNotSignedIn) || errors.Is(err, identity.ErrBrokenSignIn) {
		var none record

		return none, nil
	}

	return saved, err
}

// choose says if the key is a file: signin.json says it, else a key's file that's
// there, else the caller's wish, else the system.
func (s *State) choose(ctx context.Context, before record, wantFile bool) (bool, error) {
	if before.Address != "" {
		if wantFile && !before.KeyInFile {
			return false, identity.ErrKeyInSystemStore
		}

		return before.KeyInFile, nil
	}

	_, err := os.Lstat(s.path(keyName))

	switch {
	case err == nil:
		return true, nil
	case !errors.Is(err, fs.ErrNotExist):
		return false, fmt.Errorf("look for the key's file: %w", err)
	case !wantFile:
		return s.inFile, nil
	case s.inFile:
		return true, nil
	default:
		return true, s.noKeyInStore(ctx)
	}
}

// noKeyInStore refuses a file while the store's choice is recorded, or the system's
// store has a key. A store that stays closed and has no record doesn't: that's the
// way to a key in a file, at first and after a sign-out.
func (s *State) noKeyInStore(ctx context.Context) error {
	_, err := os.Lstat(s.path(storeName))
	if errors.Is(err, fs.ErrNotExist) {
		_, err = s.lookKey(ctx, false, errNoKey)
	}

	switch {
	case err == nil, errors.Is(err, keystore.ErrBroken):
		return identity.ErrKeyInSystemStore
	case errors.Is(err, errNoKey), errors.Is(err, identity.ErrKeychainLocked),
		errors.Is(err, identity.ErrKeychainDenied), errors.Is(err, identity.ErrNoLocalKeyStore):
		return nil
	default:
		return err
	}
}

// findOrMake returns the key, and makes one only if the place says that it has none.
// Once the system's store has answered, and before a key is made there, it records
// that choice, which then holds also without signin.json.
func (s *State) findOrMake(ctx context.Context, inFile bool) (spiffe.Key, bool, error) {
	key, err := s.lookKey(ctx, inFile, errNoKey)
	made := errors.Is(err, errNoKey)

	if !inFile && (made || err == nil) {
		err = atomicfile.Replace(s.path(storeName), nil)
		if err != nil {
			return spiffe.Key{}, false, fmt.Errorf("record the choice of the store: %w", err)
		}
	}

	if made {
		key, err = s.lookKey(ctx, inFile, nil)
	}

	return key, made && err == nil, err
}

// replace writes signin.json if the certificate fits the key. A trust bundle with a
// lower sequence number never takes the place of a higher one of the same server.
func (s *State) replace(before record, signIn identity.LocalSignIn, key spiffe.Key) error {
	const checking = "check the new sign-in"

	next, err := parse(signIn)
	if err != nil {
		return fmt.Errorf("%s: %w", checking, err)
	}

	if before.Address == next.Address && before.TrustDomain == next.TrustDomain &&
		before.bundle.Sequence() > next.bundle.Sequence() {
		next.TrustBundle, next.bundle = before.TrustBundle, before.bundle
	}

	err = next.fits(key)
	if err != nil {
		return fmt.Errorf("%s: %w", checking, err)
	}

	data, err := json.Marshal(next.LocalSignIn)
	if err == nil {
		err = atomicfile.Replace(s.path(recordName), data)
	}

	if err != nil {
		return fmt.Errorf("save the sign-in: %w", err)
	}

	return nil
}
