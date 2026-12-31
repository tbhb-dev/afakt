// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain says which names a certificate and a token have.
//
// internal/platform/spiffe is to have the names for every program. This file goes then.
package domain

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	scheme          = "spiffe"
	serverPath      = "/server"
	workerPath      = "/worker/"
	workloadPath    = "/workload/"
	workerTokenPath = "/worker-token/"
	servicePath     = "/service/"
	workerAPI       = "worker-api" // The audience of a join token.

	trustDomainSuffix = ".afakt.internal"
	maxSegment        = 128
)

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

// TrustDomainID is the ID in the authority's certificate.
func TrustDomainID(trustDomain string) *url.URL { return spiffeID(trustDomain, "") }

// ServerID is the server's ID.
func ServerID(trustDomain string) *url.URL { return spiffeID(trustDomain, serverPath) }

// WorkerID is the ID of a worker.
func WorkerID(trustDomain, workerID string) (*url.URL, error) {
	return partyID(trustDomain, workerPath, workerID)
}

// WorkloadID is the ID of a workload.
func WorkloadID(trustDomain, workloadID string) (*url.URL, error) {
	return partyID(trustDomain, workloadPath, workloadID)
}

// JoinClaims are the claims of a join token, whose subject is the worker token.
func JoinClaims(trustDomain, workerTokenID, tokenID string, now time.Time) (Claims, error) {
	subject, err := partyID(trustDomain, workerTokenPath, workerTokenID)
	if err != nil {
		return Claims{}, err
	}

	return claims(trustDomain, subject, workerAPI, tokenID, now, identity.JoinTokenLifetime), nil
}

// WorkloadClaims are the claims of a workload's token.
func WorkloadClaims(
	trustDomain string, wanted identity.WorkloadToken, tokenID string, now time.Time,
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

	subject, err := WorkloadID(trustDomain, wanted.WorkloadID)
	if err != nil {
		return Claims{}, err
	}

	made := claims(trustDomain, subject, string(wanted.Audience), tokenID, now, lifetime)
	made.Set[claimInstance] = wanted.Instance

	if vouched {
		made.Set[claimVouchedAt] = wanted.VouchedAt.Unix()
	}

	return made, nil
}

func claims(
	trustDomain string,
	subject *url.URL,
	service, tokenID string,
	now time.Time,
	lifetime time.Duration,
) Claims {
	expires := time.Unix(now.Add(lifetime).Unix(), 0).UTC()

	return Claims{
		Set: map[string]any{
			claimSubject:  subject.String(),
			claimAudience: []string{spiffeID(trustDomain, servicePath+service).String()},
			claimIssuedAt: now.Unix(),
			claimExpires:  expires.Unix(),
			claimTokenID:  tokenID,
		},
		Expires: expires,
	}
}

// partyID refuses an ID that isn't one part of a path, so that no caller's ID can name
// another kind of party.
func partyID(trustDomain, path, segment string) (*url.URL, error) {
	other := func(char rune) bool {
		return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz"+
			"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_", char)
	}
	if segment == "" || segment == "." || segment == ".." || len(segment) > maxSegment ||
		strings.ContainsFunc(segment, other) {
		return nil, fmt.Errorf("%w: %q isn't an ID", identity.ErrInvalid, segment)
	}

	return spiffeID(trustDomain, path+segment), nil
}

func spiffeID(trustDomain, path string) *url.URL {
	var id url.URL

	id.Scheme, id.Host, id.Path = scheme, trustDomain, path

	return &id
}
