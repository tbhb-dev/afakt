// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// List returns the records of the secrets that aren't deleted, sorted by name. It
// reads only the database, so it works without the value store and the lock.
func (s *Service) List(ctx context.Context) ([]secret.Secret, error) {
	return s.records.ListSecrets(ctx) //nolint:wrapcheck // The store says what failed.
}

// View returns the record of one secret that isn't deleted.
func (s *Service) View(ctx context.Context, secretID string) (secret.Secret, error) {
	record, err := s.records.ReadSecret(ctx, secretID)
	if err == nil && record.State == secret.Deleted {
		err = secret.ErrNotFound
	}

	return record, err //nolint:wrapcheck // As above.
}
