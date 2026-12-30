// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// List returns the records of the secrets that aren't deleted, sorted by name. It
// reads only the database, so it works without the value store and the lock.
func (s *Service) List(ctx context.Context) ([]secrets.Secret, error) {
	return s.records.ListSecrets(ctx)
}

// View returns the record of one secret that isn't deleted.
func (s *Service) View(ctx context.Context, secretID string) (secrets.Secret, error) {
	record, err := s.records.ReadSecret(ctx, secretID)
	if err == nil && record.State == secrets.Deleted {
		err = secrets.ErrNotFound
	}

	return record, err
}

// ReadSecret returns the record of one secret, also a deleted one, for a module that
// shows its state and version. It reads only the database.
func (s *Service) ReadSecret(ctx context.Context, secretID string) (secrets.Secret, error) {
	return s.records.ReadSecret(ctx, secretID)
}

// GetSecretsByIDs returns records for the IDs that exist, including deleted records.
func (s *Service) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	return s.records.GetSecretsByIDs(ctx, ids)
}
