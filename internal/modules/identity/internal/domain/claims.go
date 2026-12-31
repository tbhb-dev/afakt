// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain says what the authority's certificates and tokens say. The IDs, the
// audiences and the names of claims are those of internal/platform/spiffe, which the
// programs that check them use.
package domain

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	scheme            = "spiffe"
	trustDomainSuffix = ".afakt.internal"
	maxSegment        = 128
)

// The names of the standard claims that a token has.
const (
	claimSubject  = "sub"
	claimAudience = "aud"
	claimIssuedAt = "iat"
	claimExpires  = "exp"
	claimTokenID  = "jti"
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

// TrustDomainID is the ID in the authority's certificate, which has no path.
func TrustDomainID(trustDomain string) (*url.URL, error) {
	parsed, err := parse(trustDomain)
	if err != nil {
		return nil, err
	}

	var id url.URL

	id.Scheme, id.Host = scheme, parsed.String()

	return &id, nil
}

// ServerID is the server's ID.
func ServerID(trustDomain string) (*url.URL, error) {
	parsed, err := parse(trustDomain)
	if err != nil {
		return nil, err
	}

	return asURL(spiffe.ServerID(parsed)), nil
}

// WorkerID is the ID of a worker.
func WorkerID(trustDomain, workerID string) (*url.URL, error) {
	return partyURL(spiffe.WorkerID, trustDomain, workerID)
}

// WorkloadID is the ID of a workload.
func WorkloadID(trustDomain, workloadID string) (*url.URL, error) {
	return partyURL(spiffe.WorkloadID, trustDomain, workloadID)
}

// JoinClaims are the claims of a join token, whose subject is the worker token.
func JoinClaims(trustDomain, workerTokenID, tokenID string, now time.Time) (Claims, error) {
	subject, err := party(spiffe.WorkerTokenID, trustDomain, workerTokenID)
	if err != nil {
		return Claims{}, err
	}

	return claims(subject, spiffe.ServiceWorkerAPI, tokenID, now, identity.JoinTokenLifetime), nil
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

	subject, err := party(spiffe.WorkloadID, trustDomain, wanted.WorkloadID)
	if err != nil {
		return Claims{}, err
	}

	made := claims(subject, spiffe.Service(wanted.Audience), tokenID, now, lifetime)
	made.Set[spiffe.ClaimInstance] = wanted.Instance

	if vouched {
		made.Set[spiffe.ClaimVouchedAt] = wanted.VouchedAt.Unix()
	}

	return made, nil
}

// claims takes a service of the four that have an audience.
func claims(
	subject spiffe.ID,
	service spiffe.Service,
	tokenID string,
	now time.Time,
	lifetime time.Duration,
) Claims {
	audience, _ := spiffe.Audience(subject.TrustDomain(), service) // It knows each of them.
	expires := time.Unix(now.Add(lifetime).Unix(), 0).UTC()

	return Claims{
		Set: map[string]any{
			claimSubject:  subject.String(),
			claimAudience: []string{audience.String()},
			claimIssuedAt: now.Unix(),
			claimExpires:  expires.Unix(),
			claimTokenID:  tokenID,
		},
		Expires: expires,
	}
}

func parse(trustDomain string) (spiffe.TrustDomain, error) {
	parsed, err := spiffe.ParseTrustDomain(trustDomain)
	if err != nil {
		return parsed, fmt.Errorf("%w: trust domain %q: %w", identity.ErrInvalid, trustDomain, err)
	}

	return parsed, nil
}

// party refuses an ID that isn't one part of a path, so that no caller's ID can name
// another kind of party.
func party(
	name func(spiffe.TrustDomain, string) (spiffe.ID, error), trustDomain, segment string,
) (spiffe.ID, error) {
	var nobody spiffe.ID

	parsed, err := parse(trustDomain)
	if err != nil {
		return nobody, err
	}

	named, err := name(parsed, segment)
	if err != nil || len(segment) > maxSegment {
		return nobody, fmt.Errorf("%w: %q isn't an ID", identity.ErrInvalid, segment)
	}

	return named, nil
}

func partyURL(
	name func(spiffe.TrustDomain, string) (spiffe.ID, error), trustDomain, segment string,
) (*url.URL, error) {
	named, err := party(name, trustDomain, segment)
	if err != nil {
		return nil, err
	}

	return asURL(named), nil
}

// asURL is an ID with a path as a certificate takes it.
func asURL(named spiffe.ID) *url.URL {
	var id url.URL

	host, path, _ := strings.Cut(strings.TrimPrefix(named.String(), scheme+"://"), "/")
	id.Scheme, id.Host, id.Path = scheme, host, "/"+path

	return &id
}
