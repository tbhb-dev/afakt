// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/projects"
)

const defaultName = "default"

// EnsureDefault inserts the implicit default project if no project named "default"
// exists yet.
func (s Store) EnsureDefault(ctx context.Context) error {
	key, err := s.db.ID("project", projects.DefaultID)
	if err != nil {
		return fmt.Errorf("prepare default project: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("ensure default project: %w", err)
	}

	const query = `INSERT INTO projects (id, name) VALUES ($1, $2)
		ON CONFLICT (name) DO NOTHING`

	_, err = querier.ExecContext(ctx, query, key, defaultName)
	if err != nil {
		return fmt.Errorf("ensure default project: %w", err)
	}

	return nil
}
