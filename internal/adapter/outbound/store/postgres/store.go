// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // Register the database/sql driver.

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists events and agent records.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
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
		addProjectForeignKeys,
	}

	store, err := records.Open(ctx, "pgx", path, migrations...)
	if err != nil {
		return Store{}, fmt.Errorf("open postgres: %w", err)
	}

	return store, nil
}

// Connect opens the configured database without exposing credentials in errors.
func Connect(ctx context.Context, address, passwordFile string) (Store, error) {
	if passwordFile != "" {
		parsed, err := url.Parse(address)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
			return Store{}, errConnect
		}

		data, err := os.ReadFile(passwordFile) // #nosec G304 -- Operator-provided secret path.
		if err != nil {
			return Store{}, fmt.Errorf("AFAKT_POSTGRES_PASSWORD_FILE: %w", err)
		}

		query := parsed.Query()
		query.Set("password", strings.TrimRight(string(data), "\r\n"))
		parsed.RawQuery = query.Encode()
		address = parsed.String()
	}

	store, err := Open(ctx, address)
	if err != nil {
		return Store{}, errConnect
	}

	return store, nil
}

var errConnect = errors.New("cannot open PostgreSQL database")
