// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afstate keeps what af has of its sign-in on a computer, as RFC 0027 has it:
// signin.json in af's state folder, and one key that lasts, in a file beside it.
package afstate

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/keystore"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	recordName = "signin.json"
	keyName    = "af.key"
	// workloadMarker is there inside a workload only.
	workloadMarker = "/.afakt"
)

// State is af's sign-in on this computer.
type State struct {
	folder string
	marker string
}

// New returns the state in folder, which [Folder] names.
func New(folder string) *State {
	return &State{folder: folder, marker: workloadMarker}
}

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

func (s *State) path(name string) string { return filepath.Join(s.folder, name) }

// outsideWorkload fails inside a workload, before anything looks at the folder or
// the store.
func (s *State) outsideWorkload() error {
	_, err := os.Lstat(s.marker)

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

// lookKey returns the stored key. If there's none, it fails with missing, or makes
// one and stores it if missing is nil.
func (s *State) lookKey(ctx context.Context, inFile bool, missing error) (spiffe.Key, error) {
	var keeper keystore.Keeper

	key, err := keeper.Key(ctx, func() (keystore.Place, error) {
		var none keystore.Place

		// The system's store follows.
		if !inFile {
			return none, identity.ErrNoLocalKeyStore
		}

		writer := atomicfile.Writer{Fail: nil}

		return keystore.File(writer, s.folder, keyName).MustHave(missing), nil
	})
	if err != nil && !errors.Is(err, missing) {
		return spiffe.Key{}, explain(s.path(keyName), err)
	}

	return key, err
}

// explain names the key, and gives the failure its code.
func explain(name string, err error) error {
	failure, failed := errors.AsType[*keystore.Error](err)
	if errors.Is(err, keystore.ErrBroken) || failed && failure.Doing == "read" {
		return fmt.Errorf("%w: %s: %w", identity.ErrKeyUnreadable, name, err)
	}

	return fmt.Errorf("%s: %w", name, err)
}
