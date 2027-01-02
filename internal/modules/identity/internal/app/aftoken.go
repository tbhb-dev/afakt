// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// AFTokenRecords keeps the records of af's sign-in tokens.
type AFTokenRecords interface {
	CreateAFToken(ctx context.Context, token identity.AFToken) error
	// ListAFTokens returns every token, the oldest first.
	ListAFTokens(ctx context.Context) ([]identity.AFToken, error)
	// LockAFToken locks a token inside InTx. It fails with identity.ErrAFTokenNotFound.
	LockAFToken(ctx context.Context, tokenID string) (identity.AFToken, error)
	// DeleteAFToken deletes a locked token.
	DeleteAFToken(ctx context.Context, tokenID string) error
}

// CreateToken writes a token on behalf of actor, and then signs it. The caller has no
// transaction open, because the signature can need one of its own. A signature that
// fails gives the caller no string, and leaves a token that nobody can use until
// somebody deletes it.
func (a *AFSignIns) CreateToken(
	ctx context.Context, actor string,
) (identity.AFToken, identity.Token, error) {
	var (
		token identity.AFToken
		none  identity.Token
	)

	// The row and the signature take one time, so that both end at the same instant.
	// The databases keep microseconds, so the caller gets what they keep.
	now := a.issuer.deps.Now().UTC().Truncate(time.Microsecond)
	token.CreatedAt = now
	token.ExpiresAt = domain.AFTokenClaims("", "", "", now).Expires

	// A version 4 ID, which nobody can guess from the time.
	tokenID, err := typeid.FromUUID("af_token", uuid.NewV4().String())
	if err != nil {
		return identity.AFToken{}, none, fmt.Errorf("create an af token: %w", err)
	}

	token.ID = tokenID

	err = a.records.InTx(ctx, func(ctx context.Context) error {
		err := a.records.CreateAFToken(ctx, token)
		if err != nil {
			return err
		}

		return a.log.Log(ctx, afTokenRecord(actions.AFTokenCreated(), token, actor))
	})
	if err != nil {
		return identity.AFToken{}, none, fmt.Errorf("create an af token: %w", err)
	}

	signed, err := a.issuer.afToken(ctx, token.ID, func() time.Time { return now })
	if err != nil {
		return identity.AFToken{}, none, fmt.Errorf("sign an af token: %w", err)
	}

	return token, signed, nil
}

// ListTokens returns every token, the oldest first. Nothing has a signed token any more.
func (a *AFSignIns) ListTokens(ctx context.Context) ([]identity.AFToken, error) {
	tokens, err := a.records.ListAFTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("list af tokens: %w", err)
	}

	return tokens, nil
}

// DeleteToken deletes a token that nobody has used, on behalf of actor. For a used one,
// it fails with identity.ErrAFTokenUsed.
func (a *AFSignIns) DeleteToken(ctx context.Context, actor, tokenID string) error {
	err := a.records.InTx(ctx, func(ctx context.Context) error {
		token, err := a.records.LockAFToken(ctx, tokenID)

		switch {
		case err != nil:
			return err
		case !token.UsedAt.IsZero():
			return fmt.Errorf("%w: %s", identity.ErrAFTokenUsed, token.ID)
		}

		err = a.records.DeleteAFToken(ctx, token.ID)
		if err != nil {
			return err
		}

		return a.log.Log(ctx, afTokenRecord(actions.AFTokenDeleted(), token, actor))
	})
	if err != nil {
		return fmt.Errorf("delete an af token: %w", err)
	}

	return nil
}

func afTokenRecord(action audit.Action, token identity.AFToken, actor string) audit.Record {
	var record audit.Record

	record.Action, record.Actor = action, actor
	record.AFTokenID, record.ExpiresAt = token.ID, token.ExpiresAt

	return record
}
