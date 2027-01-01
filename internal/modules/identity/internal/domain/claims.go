// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain says what a token claims, and names a deployment whose operator gives
// no name. internal/platform/spiffe builds the IDs.
package domain

import (
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const trustDomainSuffix = ".afakt.internal"

// The names of a token's claims.
const (
	claimSubject  = "sub"
	claimAudience = "aud"
	claimIssuedAt = "iat"
	claimExpires  = "exp"
	claimTokenID  = "jti"
	// claimInstance is in each token of a workload, and in no join token.
	claimInstance = "https://afakt.internal/instance"
	// claimVouchedAt is only in a token for the workload API.
	claimVouchedAt = "https://afakt.internal/vouched_at"
)

// Claims are what a token says, and when it ends.
type Claims struct {
	Set     map[string]any
	Expires time.Time
}

// DefaultTrustDomain is the name of a deployment whose operator gives none. The random
// part of the deployment's ID keeps two deployments apart.
func DefaultTrustDomain(deploymentID string) (string, error) {
	identifier, err := typeid.Parse("deployment", deploymentID)
	if err != nil {
		return "", fmt.Errorf("name the trust domain: %w", err)
	}

	return strings.TrimPrefix(identifier, "deployment_") + trustDomainSuffix, nil
}

// JoinClaims are the claims of a join token.
func JoinClaims(subject, audience, tokenID string, now time.Time) Claims {
	return claims(subject, audience, tokenID, now, identity.JoinTokenLifetime)
}

// AFTokenClaims are the claims of an af sign-in token.
func AFTokenClaims(subject, audience, tokenID string, now time.Time) Claims {
	return claims(subject, audience, tokenID, now, identity.AFTokenLifetime)
}

// WorkloadClaims are the claims of a workload's token. The subject and the audience are
// the IDs for what wanted names.
func WorkloadClaims(
	subject, audience string, wanted identity.WorkloadToken, tokenID string, now time.Time,
) (Claims, error) {
	lifetime, vouched := identity.TokenLifetime, false

	switch wanted.Audience {
	case identity.AudienceWorkloadAPI:
		lifetime, vouched = identity.WorkloadAPITokenLifetime, true
	case identity.AudienceAPI, identity.AudienceModels:
	default:
		return Claims{}, fmt.Errorf("%w: no service %q", identity.ErrInvalid, wanted.Audience)
	}

	if wanted.Instance == 0 {
		return Claims{}, fmt.Errorf("%w: an instance has a number from 1", identity.ErrInvalid)
	}

	if vouched == wanted.VouchedAt.IsZero() {
		return Claims{}, fmt.Errorf("%w: only a token for the workload API says when a worker "+
			"vouched, and each one does", identity.ErrInvalid)
	}

	made := claims(subject, audience, tokenID, now, lifetime)
	made.Set[claimInstance] = wanted.Instance

	if vouched {
		made.Set[claimVouchedAt] = wanted.VouchedAt.Unix()
	}

	return made, nil
}

func claims(subject, audience, tokenID string, now time.Time, lifetime time.Duration) Claims {
	expires := time.Unix(now.Add(lifetime).Unix(), 0).UTC()

	return Claims{
		Set: map[string]any{
			claimSubject:  subject,
			claimAudience: []string{audience},
			claimIssuedAt: now.Unix(),
			claimExpires:  expires.Unix(),
			claimTokenID:  tokenID,
		},
		Expires: expires,
	}
}
