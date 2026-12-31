// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"regexp"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

var kindPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// NormalizeProvider checks a provider that's about to be saved, and returns
// it with the address in its one spelling.
func NormalizeProvider(provider forge.Provider) (forge.Provider, error) {
	address, err := ParseAddress(provider.Address)
	if err != nil {
		return forge.Provider{}, err
	}

	err = check(
		field{"provider ID", provider.ID == ""},
		field{
			"forge kind",
			len(provider.Kind) <= maxKind && kindPattern.MatchString(provider.Kind),
		},
		field{"provider's external ID", isExternalID(provider.ExternalID)},
	)
	if err != nil {
		return forge.Provider{}, err
	}

	provider.Address = address

	return provider, nil
}
