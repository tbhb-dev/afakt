// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // Register the database/sql driver.

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists events and agent records.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}

	path += separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

	migrations := []string{
		createEvents,
		createAgent,
		createWorkspaces,
		createWorkloads,
		createProjects,
		createWorkers,
		createWorkloadExecs,
		createOutboxMessages,
		createIdempotencyKeys,
	}

	store, err := records.Open(ctx, "sqlite", path, migrations...)
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}
