// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// JoinToken signs the join token of the worker token that the caller names.
<<<<<<< HEAD
func (i *Issuer) JoinToken(workerTokenID string) (identity.Token, error) {
	return i.sign(func(
		trustDomain spiffe.TrustDomain, tokenID string, now time.Time,
	) (domain.Claims, error) {
		subject, err := partyName(spiffe.WorkerTokenID, trustDomain, workerTokenID)
		if err != nil {
			return domain.Claims{}, err
		}

		audience, err := audienceName(trustDomain, spiffe.ServiceWorkerAPI)
		if err != nil {
			return domain.Claims{}, err
		}

		return domain.JoinClaims(subject.String(), audience.String(), tokenID, now), nil
=======
func (i *Issuer) JoinToken(
	ctx context.Context, workerTokenID string,
) (identity.Token, error) {
	return i.sign(ctx, func(trustDomain, tokenID string, now time.Time) (domain.Claims, error) {
		return domain.JoinClaims(trustDomain, workerTokenID, tokenID, now)
>>>>>>> origin/main
	})
}

// WorkloadToken signs one token of a workload's instance, for one service.
<<<<<<< HEAD
func (i *Issuer) WorkloadToken(wanted identity.WorkloadToken) (identity.Token, error) {
	return i.sign(func(
		trustDomain spiffe.TrustDomain, tokenID string, now time.Time,
	) (domain.Claims, error) {
		subject, err := partyName(spiffe.WorkloadID, trustDomain, wanted.WorkloadID)
		if err != nil {
			return domain.Claims{}, err
		}

		audience, err := audienceName(trustDomain, spiffe.Service(wanted.Audience))
		if err != nil {
			return domain.Claims{}, err
		}

		return domain.WorkloadClaims(
			subject.String(), audience.String(), wanted, tokenID, now,
		)
=======
func (i *Issuer) WorkloadToken(
	ctx context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	return i.sign(ctx, func(trustDomain, tokenID string, now time.Time) (domain.Claims, error) {
		return domain.WorkloadClaims(trustDomain, wanted, tokenID, now)
>>>>>>> origin/main
	})
}

func (i *Issuer) sign(
<<<<<<< HEAD
	claim func(spiffe.TrustDomain, string, time.Time) (domain.Claims, error),
=======
	ctx context.Context,
	claim func(trustDomain, tokenID string, now time.Time) (domain.Claims, error),
>>>>>>> origin/main
) (identity.Token, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return identity.Token{}, err
	}

	now := i.deps.Now()

	err = i.rotate(ctx, now)
	if err != nil {
		return identity.Token{}, err
	}

	tokenID := typeid.Suffix(now, idbytes.New())

	claims, err := claim(authority.trustDomain, tokenID, now)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	err = i.deps.Lock.Held(ctx)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	value, err := i.deps.PKI.Token(i.tokens.private, i.tokens.all[0].ID, claims.Set)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	return identity.Token{Value: value, ID: tokenID, ExpiresAt: claims.Expires}, nil
}
