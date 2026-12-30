// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"fmt"
)

// DeploymentID returns the ID that the database got from its migrations. It never
// changes, and only a copy of the database has the same one.
func (s Store) DeploymentID(ctx context.Context) (string, error) {
	var key string

	err := s.database.DB.QueryRowContext(ctx, "SELECT id FROM deployments").Scan(&key)
	if err != nil {
		return "", fmt.Errorf("read deployment ID: %w", err)
	}

	return s.database.PublicID("deployment", key)
}
