// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"regexp"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

var kindPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// NormalizeConnection checks a connection that's about to be saved, and returns
// it with the address in its one spelling.
func NormalizeConnection(connection forge.Connection) (forge.Connection, error) {
	address, err := ParseAddress(connection.Address)
	if err != nil {
		return forge.Connection{}, err
	}

	err = check(
		field{"connection ID", connection.ID == ""},
		field{
			"forge kind",
			len(connection.Kind) <= maxKind && kindPattern.MatchString(connection.Kind),
		},
	)
	if err != nil {
		return forge.Connection{}, err
	}

	connection.Address = address

	return connection, nil
}
