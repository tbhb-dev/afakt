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
func (i *Issuer) JoinToken(
	ctx context.Context, workerTokenID string,
) (identity.Token, error) {
	return i.oneTimeToken(
		ctx, i.deps.Now,
		spiffe.WorkerTokenID, workerTokenID, spiffe.ServiceWorkerAPI, domain.JoinClaims,
	)
}

// AFToken signs the sign-in token of the af token that the caller names.
func (i *Issuer) AFToken(
	ctx context.Context, afTokenID string,
) (identity.Token, error) {
	return i.afToken(ctx, afTokenID, i.deps.Now)
}

// afToken is [Issuer.AFToken] at the time of a caller that has recorded the token's end.
func (i *Issuer) afToken(
	ctx context.Context, afTokenID string, now func() time.Time,
) (identity.Token, error) {
	return i.oneTimeToken(
		ctx, now, spiffe.AFTokenID, afTokenID, spiffe.ServiceAFAPI, domain.AFTokenClaims,
	)
}

func (i *Issuer) oneTimeToken(
	ctx context.Context,
	clock func() time.Time,
	build func(spiffe.TrustDomain, string) (spiffe.ID, error),
	partyID string,
	service spiffe.Service,
	makeClaims func(subject, audience, tokenID string, now time.Time) domain.Claims,
) (identity.Token, error) {
	return i.sign(ctx, clock, func(
		trustDomain spiffe.TrustDomain, tokenID string, now time.Time,
	) (domain.Claims, error) {
		subject, err := partyName(build, trustDomain, partyID)
		if err != nil {
			return domain.Claims{}, err
		}

		audience, err := audienceName(trustDomain, service)
		if err != nil {
			return domain.Claims{}, err
		}

		return makeClaims(subject.String(), audience.String(), tokenID, now), nil
	})
}

// WorkloadToken signs one token of a workload's instance, for one service.
func (i *Issuer) WorkloadToken(
	ctx context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	return i.sign(ctx, i.deps.Now, func(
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
	})
}

func (i *Issuer) sign(
	ctx context.Context,
	clock func() time.Time,
	claim func(spiffe.TrustDomain, string, time.Time) (domain.Claims, error),
) (identity.Token, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return identity.Token{}, err
	}

	now := clock()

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
