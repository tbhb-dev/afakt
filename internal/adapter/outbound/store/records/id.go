// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import "go.tbhb.dev/afakt/internal/domain/typeid"

func (s Store) databaseID(prefix, identifier string) (string, error) {
	if s.postgres {
		return typeid.UUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}

func (s Store) publicID(prefix, identifier string) (string, error) {
	if s.postgres {
		return typeid.FromUUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}
