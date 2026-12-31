// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// NormalizeInstallation checks an installation that's about to be saved, and
// returns it with its provider's ID in the form with the prefix.
func NormalizeInstallation(installation forge.Installation) (forge.Installation, error) {
	providerID, err := typeid.Parse(forge.ProviderKind.IDPrefix(), installation.ProviderID)
	if err != nil {
		return forge.Installation{}, forge.ErrProviderUnknown
	}

	state := installation.State

	err = check(
		field{"installation ID", installation.ID == ""},
		field{"installation's external ID", isExternalID(installation.ExternalID)},
		field{"account", isName(installation.Account)},
		field{"state", state == forge.InstallationActive || state == forge.InstallationRemoved},
	)
	if err != nil {
		return forge.Installation{}, err
	}

	installation.ProviderID = providerID

	return installation, nil
}

// CheckInstallation says whether a project can get a repository through an
// installation that afakt knows.
func CheckInstallation(installation forge.Installation) error {
	if installation.State == forge.InstallationRemoved {
		return forge.ErrInstallationRemoved
	}

	return nil
}
