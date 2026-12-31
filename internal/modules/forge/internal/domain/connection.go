// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// NormalizeConnection checks a connection that's about to be saved, and
// returns it with its provider's ID in the form with the prefix.
func NormalizeConnection(connection forge.Connection) (forge.Connection, error) {
	providerID, err := typeid.Parse(forge.ProviderKind.IDPrefix(), connection.ProviderID)
	if err != nil {
		return forge.Connection{}, forge.ErrProviderUnknown
	}

	state := connection.State

	err = check(
		field{"connection ID", connection.ID == ""},
		field{"connection's external ID", isExternalID(connection.ExternalID)},
		field{"account", isName(connection.Account)},
		field{"state", state == forge.ConnectionActive || state == forge.ConnectionRemoved},
	)
	if err != nil {
		return forge.Connection{}, err
	}

	connection.ProviderID = providerID

	return connection, nil
}

// CheckConnection says whether a project can get a repository through an
// connection that afakt knows.
func CheckConnection(connection forge.Connection) error {
	if connection.State == forge.ConnectionRemoved {
		return forge.ErrConnectionRemoved
	}

	return nil
}
