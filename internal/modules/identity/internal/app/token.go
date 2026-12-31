// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"crypto"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// tokenKey signs tokens. It's only ever in memory. The zero value is no key.
type tokenKey struct {
	id     string
	key    secrets.Bytes
	public crypto.PublicKey
	madeAt time.Time
}

// TokenKeys returns the public keys that a token can have its signature from, by their
// key IDs: the current one, and for an hour the one before.
func (i *Issuer) TokenKeys() (map[string]crypto.PublicKey, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	_, err := i.started()
	if err != nil {
		return nil, err
	}

	now := i.deps.Now()

	err = i.rotate(now)
	if err != nil {
		return nil, err
	}

	keys := map[string]crypto.PublicKey{i.current.id: i.current.public}

	until := i.previous.madeAt.Add(identity.TokenKeyLifetime + identity.TokenKeyGrace)
	if i.previous.id != "" && now.Before(until) {
		keys[i.previous.id] = i.previous.public
	}

	return keys, nil
}

// JoinToken signs the join token of the worker token that the caller names.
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
	})
}

// WorkloadToken signs one token of a workload's instance, for one service.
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
	})
}

func (i *Issuer) sign(
	claim func(spiffe.TrustDomain, string, time.Time) (domain.Claims, error),
) (identity.Token, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return identity.Token{}, err
	}

	now := i.deps.Now()

	err = i.rotate(now)
	if err != nil {
		return identity.Token{}, err
	}

	tokenID := typeid.Suffix(now, idbytes.New())

	claims, err := claim(authority.trustDomain, tokenID, now)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	value, err := i.deps.PKI.Token(i.current.key, i.current.id, claims.Set)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	return identity.Token{Value: value, ID: tokenID, ExpiresAt: claims.Expires}, nil
}

// rotate makes a new token key if there's none, or the current one is a day old. The
// caller has the mutex.
func (i *Issuer) rotate(now time.Time) error {
	if i.current.id != "" && now.Before(i.current.madeAt.Add(identity.TokenKeyLifetime)) {
		return nil
	}

	key, err := i.deps.PKI.NewKey()
	if err != nil {
		return fmt.Errorf("make a token key: %w", err)
	}

	signer, err := i.deps.PKI.Signer(key)
	if err != nil {
		return fmt.Errorf("make a token key: %w", err)
	}

	i.previous = i.current
	i.current = tokenKey{typeid.Suffix(now, idbytes.New()), key, signer.Public(), now}

	return nil
}
