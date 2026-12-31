// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// maxPartyID is the longest ID of a party that the authority puts into a name.
const maxPartyID = 128

// The builders of internal/platform/spiffe make each name. What one of them refuses is
// identity.ErrInvalid for the module's callers.

func parseTrustDomain(name string) (spiffe.TrustDomain, error) {
	parsed, err := spiffe.ParseTrustDomain(name)
	if err != nil {
		return spiffe.TrustDomain{}, fmt.Errorf("%w: trust domain %q: %w",
			identity.ErrInvalid, name, err)
	}

	return parsed, nil
}

// partyName names the party with the ID that a caller gives.
func partyName(
	build func(spiffe.TrustDomain, string) (spiffe.ID, error),
	trustDomain spiffe.TrustDomain,
	partyID string,
) (spiffe.ID, error) {
	if len(partyID) > maxPartyID {
		return spiffe.ID{}, fmt.Errorf("%w: an ID has at most %d bytes",
			identity.ErrInvalid, maxPartyID)
	}

	named, err := build(trustDomain, partyID)
	if err != nil {
		return spiffe.ID{}, fmt.Errorf("%w: %q: %w", identity.ErrInvalid, partyID, err)
	}

	return named, nil
}

func audienceName(trustDomain spiffe.TrustDomain, service spiffe.Service) (spiffe.ID, error) {
	named, err := spiffe.Audience(trustDomain, service)
	if err != nil {
		return spiffe.ID{}, fmt.Errorf("%w: no service %q: %w", identity.ErrInvalid, service, err)
	}

	return named, nil
}
