// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// SaveProvider inserts a provider unless one has its address and external ID,
// and returns the one that's there. It refuses another kind of forge at an
// address.
func (s *Store) SaveProvider(
	ctx context.Context, provider forge.Provider, attribution app.Attribution,
) (forge.Provider, error) {
	err := s.InTx(ctx, func(ctx context.Context) error {
		return s.saveProvider(ctx, &provider, attribution)
	})
	if err != nil {
		return forge.Provider{}, fmt.Errorf("write provider: %w", err)
	}

	return provider, nil
}

// saveProvider sets the provider's ID.
func (s *Store) saveProvider(
	ctx context.Context, provider *forge.Provider, attribution app.Attribution,
) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	err = s.checkKind(ctx, transaction, *provider)
	if err != nil {
		return err
	}

	identifier, key, err := s.newID(forge.ProviderKind, attribution)
	if err != nil {
		return err
	}

	const insert = `INSERT INTO forge_providers
		(id, created_at, updated_at, address, external_id, kind)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (address, external_id) DO NOTHING RETURNING id`

	created := s.db.TimeValue(attribution.At)

	isNew, err := inserted(ctx, transaction, insert, key, created, created,
		provider.Address, provider.ExternalID, provider.Kind)
	if err != nil {
		return err
	}

	if isNew {
		provider.ID = identifier

		return s.record(ctx, revision(forge.ProviderKind, identifier, "", 1,
			history.Field{Name: "kind", Value: provider.Kind},
			history.Field{Name: "address", Value: provider.Address},
			history.Field{Name: fieldExternalID, Value: provider.ExternalID}), attribution)
	}

	const read = "SELECT id FROM forge_providers WHERE address=$1 AND external_id=$2"

	err = transaction.QueryRowContext(ctx, read, provider.Address, provider.ExternalID).
		Scan(&provider.ID)
	if err != nil {
		return fmt.Errorf("read provider: %w", err)
	}

	return s.publicID(forge.ProviderKind, &provider.ID)
}

// checkKind refuses a provider whose address has another kind of forge. No
// constraint says that, so on PostgreSQL the saves of providers take turns until
// their transactions end. SQLite's transactions take turns already.
func (s *Store) checkKind(
	ctx context.Context, transaction database.Querier, provider forge.Provider,
) error {
	if s.db.ForUpdate() != "" {
		// Reads and the foreign keys to a provider don't wait for this lock.
		const lock = "LOCK TABLE forge_providers IN SHARE ROW EXCLUSIVE MODE"

		_, err := transaction.ExecContext(ctx, lock)
		if err != nil {
			return fmt.Errorf("lock providers: %w", err)
		}
	}

	const query = "SELECT count(*) FROM forge_providers WHERE address=$1 AND kind<>$2"

	var others int

	err := transaction.QueryRowContext(ctx, query, provider.Address, provider.Kind).Scan(&others)
	if err != nil {
		return fmt.Errorf("read providers: %w", err)
	}

	if others > 0 {
		return fmt.Errorf("%w: forge kind", forge.ErrInvalid)
	}

	return nil
}
