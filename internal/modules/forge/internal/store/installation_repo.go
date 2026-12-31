// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// SaveInstallation inserts an installation unless its provider has one with
// its ID at the forge. Of one that's there, it updates the account's name and
// the state. It writes history and an event only for what changed.
func (s *Store) SaveInstallation(
	ctx context.Context, installation forge.Installation, stamp app.Stamp,
) (forge.Installation, error) {
	err := s.InTx(ctx, func(ctx context.Context) error {
		return s.saveInstallation(ctx, &installation, stamp)
	})
	if err != nil {
		return forge.Installation{}, fmt.Errorf("write installation: %w", err)
	}

	return installation, nil
}

// saveInstallation sets the installation's ID.
func (s *Store) saveInstallation(
	ctx context.Context, installation *forge.Installation, stamp app.Stamp,
) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	providerKey, err := s.providerKey(ctx, transaction, installation.ProviderID)
	if err != nil {
		return err
	}

	identifier, key, err := s.newID(forge.InstallationKind, stamp)
	if err != nil {
		return err
	}

	const insert = `INSERT INTO forge_installations
		(id, created_at, updated_at, forge_provider_id, external_id, account_name, state)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (forge_provider_id, external_id) DO NOTHING RETURNING id`

	at := s.db.TimeValue(stamp.At)

	isNew, err := inserted(ctx, transaction, insert, key, at, at,
		providerKey, installation.ExternalID, installation.Account, installation.State)
	if err != nil {
		return err
	}

	if !isNew {
		return s.updateInstallation(ctx, transaction, providerKey, installation, stamp)
	}

	installation.ID = identifier

	return s.record(ctx, revision(forge.InstallationKind, identifier, "", 1,
		history.Field{Name: "forgeProviderID", Value: installation.ProviderID},
		history.Field{Name: "externalID", Value: installation.ExternalID},
		history.Field{Name: "accountName", Value: installation.Account},
		history.Field{Name: "state", Value: string(installation.State)}), stamp)
}

// providerKey returns the form of a provider's ID that the database keeps.
// Nothing deletes a provider, so one that's there stays.
func (s *Store) providerKey(
	ctx context.Context, transaction database.Querier, providerID string,
) (string, error) {
	key, err := s.db.ID(forge.ProviderKind.IDPrefix(), providerID)
	if err != nil {
		return "", forge.ErrProviderUnknown
	}

	const query = "SELECT id FROM forge_providers WHERE id=$1"

	err = database.WriteOne(
		transaction.QueryRowContext(ctx, query, key),
		forge.ErrProviderUnknown,
	)
	if err != nil {
		return "", fmt.Errorf("find provider: %w", err)
	}

	return key, nil
}

// updateInstallation locks the installation that's there, so that two saves
// take turns and each has a revision of its own.
func (s *Store) updateInstallation(
	ctx context.Context, transaction database.Querier, providerKey string,
	installation *forge.Installation, stamp app.Stamp,
) error {
	old := *installation

	number, err := s.lockInstallation(ctx, transaction, providerKey, &old)
	if err != nil {
		return err
	}

	installation.ID = old.ID

	var changed []history.Field

	if installation.Account != old.Account {
		changed = append(changed, history.Field{Name: "accountName", Value: installation.Account})
	}

	if installation.State != old.State {
		changed = append(changed, history.Field{Name: "state", Value: string(installation.State)})
	}

	if len(changed) == 0 {
		return nil
	}

	key, err := s.db.ID(forge.InstallationKind.IDPrefix(), installation.ID)
	if err != nil {
		return fmt.Errorf("update installation: %w", err)
	}

	number++

	const update = `UPDATE forge_installations
		SET updated_at=$1, revision=$2, account_name=$3, state=$4 WHERE id=$5`

	_, err = transaction.ExecContext(ctx, update,
		s.db.TimeValue(stamp.At), number, installation.Account, installation.State, key)
	if err != nil {
		return fmt.Errorf("update installation: %w", err)
	}

	return s.record(ctx,
		revision(forge.InstallationKind, installation.ID, "", number, changed...), stamp)
}

// lockInstallation reads the installation of a provider by its ID at the
// forge into installation, and returns its revision. Nothing else changes it
// until the transaction ends.
func (s *Store) lockInstallation(
	ctx context.Context, transaction database.Querier, providerKey string,
	installation *forge.Installation,
) (uint64, error) {
	query := `SELECT id, revision, account_name, state FROM forge_installations
		WHERE forge_provider_id=$1 AND external_id=$2` + s.db.ForUpdate()

	var number uint64

	err := transaction.QueryRowContext(ctx, query, providerKey, installation.ExternalID).
		Scan(&installation.ID, &number, &installation.Account, &installation.State)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, forge.ErrInstallationUnknown
	case err != nil:
		return 0, fmt.Errorf("read installation: %w", err)
	default:
		return number, s.publicID(forge.InstallationKind, &installation.ID)
	}
}

// LockInstallation reads the installation that the forge at this address knows
// by this ID. No save changes it until the transaction ends.
func (s *Store) LockInstallation(
	ctx context.Context, forgeAddress, externalID string,
) (forge.Installation, error) {
	var installation forge.Installation

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return installation, fmt.Errorf("reach the database: %w", err)
	}

	const query = "SELECT id FROM forge_providers WHERE address=$1"

	var providerKey string

	err = transaction.QueryRowContext(ctx, query, forgeAddress).Scan(&providerKey)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return installation, forge.ErrInstallationUnknown
	case err != nil:
		return installation, fmt.Errorf("find provider: %w", err)
	}

	installation.ProviderID, installation.ExternalID = providerKey, externalID

	err = s.publicID(forge.ProviderKind, &installation.ProviderID)
	if err != nil {
		return forge.Installation{}, err
	}

	_, err = s.lockInstallation(ctx, transaction, providerKey, &installation)
	if err != nil {
		return forge.Installation{}, err
	}

	return installation, nil
}
