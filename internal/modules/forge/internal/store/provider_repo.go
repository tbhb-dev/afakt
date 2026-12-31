// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// SaveProvider inserts a provider unless one has its address, and returns
// the one that's there. It refuses another kind of forge at that address.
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

	identifier, key, err := s.newID(forge.ProviderKind, attribution)
	if err != nil {
		return err
	}

	const insert = `INSERT INTO forge_providers (id, created_at, updated_at, address, kind)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (address) DO NOTHING RETURNING id`

	created := s.db.TimeValue(attribution.At)

	isNew, err := inserted(
		ctx,
		transaction,
		insert,
		key,
		created,
		created,
		provider.Address,
		provider.Kind,
	)
	if err != nil {
		return err
	}

	if isNew {
		provider.ID = identifier

		return s.record(ctx, revision(forge.ProviderKind, identifier, "", 1,
			history.Field{Name: "kind", Value: provider.Kind},
			history.Field{Name: "address", Value: provider.Address}), attribution)
	}

	// A new statement sees what another transaction has just committed.
	const read = "SELECT id, kind FROM forge_providers WHERE address=$1"

	var kind string

	err = transaction.QueryRowContext(ctx, read, provider.Address).Scan(&provider.ID, &kind)
	if err != nil {
		return fmt.Errorf("read provider: %w", err)
	}

	if kind != provider.Kind {
		return fmt.Errorf("%w: forge kind", forge.ErrInvalid)
	}

	return s.publicID(forge.ProviderKind, &provider.ID)
}
