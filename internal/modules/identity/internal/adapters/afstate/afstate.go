// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afstate keeps what af has of its sign-in on a computer, as RFC 0027 has it:
// signin.json in af's state folder, and one key that lasts, in the system's store of
// secrets or in a file beside it.
package afstate

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/keystore"
	"go.tbhb.dev/afakt/internal/platform/keystore/osdrivers/keyplace"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	recordName = "signin.json"
	lockName   = "signin.lock"
	keyName    = "af.key"
	// storeName is an empty file, which records the choice of the system's store.
	storeName = "signin.store"
	// itemName is outside afakt/, where a server of the same user deletes what it
	// has no record of.
	itemName = "afakt-af/key"
	// WorkloadMarker is there inside a workload only.
	WorkloadMarker = "/.afakt"
)

// SystemStore is the system's store of secrets, as the host's driver is.
type SystemStore interface {
	keystore.Store
	// ForbidPrompts makes a call that would open a window fail instead.
	ForbidPrompts() error
}

// State is af's sign-in on this computer.
type State struct {
	folder string
	store  SystemStore
	marker string
	inFile bool // This system keeps a new key in a file.
}

// New returns the state in folder, which [Folder] names.
func New(folder string, store SystemStore) *State {
	return &State{folder: folder, store: store, marker: WorkloadMarker, inFile: keyplace.InFile()}
}

// Format masks all of it. fmt follows a pointer into a store that holds keys.
func (*State) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, "[secret]") }

// Folder returns af's state folder: af's own folder in the state folder of afakt's
// programs.
func Folder(lookup folders.Lookup) (string, error) {
	var resolver folders.Resolver

	paths, err := resolver.Resolve(lookup, folders.Assets{File: "", Env: ""}, true)
	if err == nil && !filepath.IsAbs(paths.State) {
		err = fmt.Errorf("no absolute home folder: %w", os.ErrInvalid)
	}

	if err != nil {
		return "", fmt.Errorf("find the state folder of af: %w", err)
	}

	return filepath.Join(paths.State, "af"), nil
}

// Load returns the sign-in and its key, which fits its certificate. It takes no lock
// and writes nothing, so a command in a read-only sandbox can call it. It doesn't
// check if the certificate has ended.
func (s *State) Load(ctx context.Context) (identity.LocalSignIn, spiffe.Key, error) {
	var (
		none identity.LocalSignIn
		key  spiffe.Key
	)

	err := s.outsideWorkload()
	if err != nil {
		return none, key, err
	}

	saved, err := s.read()
	if err != nil {
		return none, key, err
	}

	gone := fmt.Errorf("%w: the key of the saved sign-in is gone", identity.ErrNotSignedIn)

	key, err = s.lookKey(ctx, saved.KeyInFile, gone)
	if err == nil {
		err = saved.fits(key)
		if err != nil {
			err = s.broken(err)
		}
	}

	if err != nil {
		return none, spiffe.Key{}, err
	}

	return saved.LocalSignIn, key, nil
}

// Inspect returns the sign-in record and the name of its key's location. It
// reads no key, so status also works when the store is locked.
func (s *State) Inspect() (identity.LocalSignIn, string, error) {
	err := s.outsideWorkload()
	if err != nil {
		return identity.LocalSignIn{}, "", err
	}

	record, err := s.read()
	if err != nil {
		return identity.LocalSignIn{}, "", err
	}

	location := "system store item " + itemName
	if record.KeyInFile {
		location = s.path(keyName)
	}

	return record.LocalSignIn, location, nil
}

// Inside sets the marker that identifies a workload.
func (s *State) Inside(path string) { s.marker = path }

func (s *State) path(name string) string { return filepath.Join(s.folder, name) }

func (s *State) outsideWorkload() error { return OutsideWorkload(s.marker) }

// OutsideWorkload fails when marker identifies a workload.
func OutsideWorkload(marker string) error {
	_, err := os.Lstat(marker)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("look if this is a workload: %w", err)
	default:
		return identity.ErrInWorkload
	}
}

var (
	errForm    = errors.New("it doesn't have the form of a sign-in")
	errAddress = errors.New("its address isn't https://HOST or https://HOST:PORT")
)

// record is a sign-in whose parts all have their form.
type record struct {
	identity.LocalSignIn

	bundle spiffe.Bundle
	party  spiffe.ID
}

// read returns the saved sign-in. Only a missing file means that there's none.
func (s *State) read() (record, error) {
	var none record

	data, err := atomicfile.Read(s.path(recordName))

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return none, identity.ErrNotSignedIn
	case err != nil:
		return none, fmt.Errorf("read the saved sign-in: %w", err)
	}

	var (
		signIn identity.LocalSignIn
		parts  map[string]jsontext.Value
	)

	// Each of the six parts is there once, and nothing else is.
	const count = 6

	if json.Unmarshal(data, &parts) != nil || len(parts) != count ||
		json.Unmarshal(data, &signIn, json.RejectUnknownMembers(true)) != nil {
		return none, s.broken(errForm)
	}

	saved, err := parse(signIn)
	if err != nil {
		return none, s.broken(err)
	}

	return saved, nil
}

// broken names the file, which never counts as signed out.
func (s *State) broken(reason error) error {
	return fmt.Errorf("%s: %w: %w", s.path(recordName), identity.ErrBrokenSignIn, reason)
}

func parse(signIn identity.LocalSignIn) (record, error) {
	var none record

	domain, errDomain := spiffe.ParseTrustDomain(signIn.TrustDomain)
	bundle, errBundle := spiffe.ParseBundle(domain, signIn.TrustBundle)
	party, errID := spiffe.AFID(domain, signIn.ClientID)

	err := errors.Join(errDomain, errBundle, errID)
	if err == nil && !joinstring.ValidAddress(signIn.Address) {
		err = errAddress
	}

	if err != nil {
		return none, err
	}

	return record{LocalSignIn: signIn, bundle: bundle, party: party}, nil
}

// fits checks the certificate against the saved bundle, the ID and the key.
func (r record) fits(key spiffe.Key) error {
	_, err := spiffe.Issued(r.Certificate, r.bundle, r.party, key)
	if err != nil {
		return fmt.Errorf("check the certificate: %w", err)
	}

	return nil
}

// place returns where a key is in this choice, and what a person calls it.
func (s *State) place(inFile bool) (keystore.Place, string, error) {
	var none keystore.Place

	if inFile {
		writer := atomicfile.Writer{Fail: nil}

		return keystore.File(writer, s.folder, keyName), s.path(keyName), nil
	}

	const name = "the item " + itemName + " of the system's store"

	// Before each use: a program that nobody watches must never open a window.
	err := s.store.ForbidPrompts()
	if err != nil {
		return none, name, fmt.Errorf("turn off the windows of the system's store: %w", err)
	}

	return keystore.Item(s.store, itemName), name, nil
}

// lookKey returns the stored key. If there's none, it fails with missing, or makes
// one and stores it if missing is nil.
func (s *State) lookKey(ctx context.Context, inFile bool, missing error) (spiffe.Key, error) {
	var (
		keeper keystore.Keeper
		name   string
	)

	key, err := keeper.Key(ctx, func() (keystore.Place, error) {
		place, called, err := s.place(inFile)
		name = called

		return place.MustHave(missing), err
	})
	if err != nil && !errors.Is(err, missing) {
		return spiffe.Key{}, explain(inFile, name, err)
	}

	return key, err
}

// explain names the key, and gives the failure its code.
func explain(inFile bool, name string, err error) error {
	var code error

	failure, failed := errors.AsType[*keystore.Error](err)

	switch {
	case errors.Is(err, secret.ErrLocked):
		code = identity.ErrKeychainLocked
	case errors.Is(err, secret.ErrDenied):
		code = identity.ErrKeychainDenied
	case errors.Is(err, secret.ErrNoStore):
		code = identity.ErrNoLocalKeyStore
	case errors.Is(err, keystore.ErrBroken), inFile && failed && failure.Doing == "read":
		code = identity.ErrKeyUnreadable
	default:
		return fmt.Errorf("%s: %w", name, err)
	}

	return fmt.Errorf("%w: %s: %w", code, name, err)
}
