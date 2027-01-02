// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const (
	afTokenPrefix = "af_token"
	afRecordQuery = `SELECT id, created_at, expires_at, used_at, af_sign_in_id, key_sha256,
		computer_name FROM af_tokens`
)

// CreateAFToken writes a token that nobody has used.
func (s *Store) CreateAFToken(ctx context.Context, token identity.AFToken) error {
	key, err := s.db.ID(afTokenPrefix, token.ID)
	if err != nil {
		return fmt.Errorf("%w: the ID of an af token: %w", identity.ErrInvalid, err)
	}

	_, err = s.exec(ctx, `INSERT INTO af_tokens (id, created_at, updated_at, expires_at)
		VALUES ($1,$2,$2,$3)`,
		key, s.db.TimeValue(token.CreatedAt), s.db.TimeValue(token.ExpiresAt))
	if err != nil {
		return fmt.Errorf("write an af token: %w", err)
	}

	return nil
}

// ListAFTokens returns every token, the oldest first.
func (s *Store) ListAFTokens(ctx context.Context) ([]identity.AFToken, error) {
	tokens, err := list(ctx, s, s.scanAFToken, afRecordQuery+" ORDER BY created_at, id")
	if err != nil {
		return nil, fmt.Errorf("list the af tokens: %w", err)
	}

	return tokens, nil
}

// LockAFToken reads a token and locks its row until the caller's transaction ends. It
// fails with identity.ErrAFTokenNotFound, also for an ID of another form.
func (s *Store) LockAFToken(ctx context.Context, tokenID string) (identity.AFToken, error) {
	key, err := s.db.ID(afTokenPrefix, tokenID)
	if err != nil {
		return identity.AFToken{}, identity.ErrAFTokenNotFound
	}

	var token identity.AFToken

	err = s.one(ctx, identity.ErrAFTokenNotFound, func(scan func(...any) error) error {
		var err error

		token, err = s.scanAFToken(scan)

		return err
	}, afRecordQuery+" WHERE id=$1"+s.db.ForUpdate(), key)

	return token, err
}

// UseAFToken writes when, and for which sign-in, key and computer a token was used. One
// statement checks that nobody has, and writes. It fails with identity.ErrAFTokenUsed
// for a token that it can't use.
func (s *Store) UseAFToken(ctx context.Context, token identity.AFToken) error {
	key, err := s.db.ID(afTokenPrefix, token.ID)
	if err != nil || !isSignInID(token.AFID) {
		return fmt.Errorf("%w: the IDs of a used af token", identity.ErrInvalid)
	}

	rows, err := s.exec(ctx, `UPDATE af_tokens SET used_at=$2, af_sign_in_id=$3, key_sha256=$4,
		computer_name=$5, updated_at=`+s.db.Now()+` WHERE id=$1 AND used_at IS NULL`,
		key, s.db.TimeValue(token.UsedAt), token.AFID, token.KeySHA256, token.Computer)

	switch {
	case err != nil:
		return fmt.Errorf("use an af token: %w", err)
	case rows == 0:
		return identity.ErrAFTokenUsed
	default:
		return nil
	}
}

// DeleteAFToken deletes a locked token.
func (s *Store) DeleteAFToken(ctx context.Context, tokenID string) error {
	key, err := s.db.ID(afTokenPrefix, tokenID)
	if err != nil {
		return identity.ErrAFTokenNotFound
	}

	_, err = s.exec(ctx, "DELETE FROM af_tokens WHERE id=$1", key)
	if err != nil {
		return fmt.Errorf("delete an af token: %w", err)
	}

	return nil
}

func (s *Store) scanAFToken(scan func(...any) error) (identity.AFToken, error) {
	var (
		token                  identity.AFToken
		key                    string
		signIn, hash, computer sql.NullString
		created, expires, used database.Time
	)

	err := scan(&key, &created, &expires, &used, &signIn, &hash, &computer)
	if err != nil {
		return token, err
	}

	var keyErr error

	token.ID, keyErr = s.db.PublicID(afTokenPrefix, key)
	token.CreatedAt, token.ExpiresAt, token.UsedAt = created.Time, expires.Time, used.Time
	token.AFID, token.KeySHA256, token.Computer = signIn.String, hash.String, computer.String

	return token, errors.Join(keyErr)
}
