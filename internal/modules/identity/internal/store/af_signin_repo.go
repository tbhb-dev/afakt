// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"uuid"

	_ "embed" // The statements are files.

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

var (
	//go:embed queries/select_af_signins.sql
	selectAFSignIns string
	//go:embed queries/write_af_signin.sql
	writeAFSignIn string
	//go:embed queries/delete_af_signin.sql
	deleteAFSignIn string
)

// isSignInID says whether afID is a UUID in its canonical form. Only that form names one
// sign-in the same way in both databases and in the subject of its certificates.
func isSignInID(afID string) bool {
	parsed, err := uuid.Parse(afID)

	return err == nil && parsed.String() == afID
}

// isKeyHash says whether hash is a SHA-256 in 64 lowercase hex digits.
func isKeyHash(hash string) bool {
	sum, err := hex.DecodeString(hash)

	return err == nil && len(sum) == sha256.Size && hex.EncodeToString(sum) == hash
}

// WriteAFSignIn writes a sign-in. One with an ID that exists gets the new time, key and
// computer name.
func (s *Store) WriteAFSignIn(ctx context.Context, signIn identity.AFSignIn) error {
	if !isSignInID(signIn.ID) {
		return fmt.Errorf("%w: the ID of an af sign-in", identity.ErrInvalid)
	}

	if !isKeyHash(signIn.KeySHA256) {
		return fmt.Errorf("%w: the key's hash of an af sign-in", identity.ErrInvalid)
	}

	_, err := s.exec(ctx, writeAFSignIn,
		signIn.ID, s.db.TimeValue(signIn.SignedInAt), signIn.KeySHA256, signIn.Computer)
	if err != nil {
		return fmt.Errorf("write an af sign-in: %w", err)
	}

	return nil
}

// ReadAFSignIn returns one sign-in, or fails with identity.ErrAFSignInNotFound.
func (s *Store) ReadAFSignIn(ctx context.Context, afID string) (identity.AFSignIn, error) {
	return s.oneAFSignIn(ctx, afID, "")
}

// LockAFSignIn is [Store.ReadAFSignIn], and locks the row until the caller's transaction
// ends.
func (s *Store) LockAFSignIn(ctx context.Context, afID string) (identity.AFSignIn, error) {
	return s.oneAFSignIn(ctx, afID, s.db.ForUpdate())
}

func (s *Store) oneAFSignIn(
	ctx context.Context, afID, lock string,
) (identity.AFSignIn, error) {
	var signIn identity.AFSignIn

	if !isSignInID(afID) {
		return signIn, identity.ErrAFSignInNotFound
	}

	err := s.one(ctx, identity.ErrAFSignInNotFound, func(scan func(...any) error) error {
		var err error

		signIn, err = scanAFSignIn(scan)

		return err
	}, selectAFSignIns+" WHERE id=$2"+lock, spiffe.AFPath(""), afID)

	return signIn, err
}

// ListAFSignIns returns every sign-in, the one that signed in longest ago first.
func (s *Store) ListAFSignIns(ctx context.Context) ([]identity.AFSignIn, error) {
	signIns, err := list(ctx, s, scanAFSignIn,
		selectAFSignIns+" ORDER BY signed_in_at, id", spiffe.AFPath(""))
	if err != nil {
		return nil, fmt.Errorf("list the af sign-ins: %w", err)
	}

	return signIns, nil
}

// DeleteAFSignIn deletes a sign-in and returns its computer's name, or fails with
// identity.ErrAFSignInNotFound. The token that it came from stays as it is, and so do
// the entries of its certificates.
func (s *Store) DeleteAFSignIn(ctx context.Context, afID string) (string, error) {
	var computer string

	if !isSignInID(afID) {
		return computer, identity.ErrAFSignInNotFound
	}

	err := s.one(ctx, identity.ErrAFSignInNotFound, func(scan func(...any) error) error {
		return scan(&computer)
	}, deleteAFSignIn, afID)

	return computer, err
}

func scanAFSignIn(scan func(...any) error) (identity.AFSignIn, error) {
	var (
		signIn          identity.AFSignIn
		signedIn, until database.Time
	)

	err := scan(&signIn.ID, &signedIn, &signIn.KeySHA256, &signIn.Computer, &until)
	signIn.SignedInAt, signIn.CertificateUntil = signedIn.Time, until.Time

	return signIn, err
}
