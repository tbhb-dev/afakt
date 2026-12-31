// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package database

import (
	"context"
	"fmt"
)

// DeploymentID returns the ID that the database got from its migrations. It never
// changes, and only a copy of the database has the same one.
func (db *DB) DeploymentID(ctx context.Context) (string, error) {
	var key string

	err := db.pool.QueryRowContext(ctx, "SELECT id FROM deployments").Scan(&key)
	if err != nil {
		return "", fmt.Errorf("read deployment ID: %w", err)
	}

	return db.For("platform").PublicID("deployment", key)
}
