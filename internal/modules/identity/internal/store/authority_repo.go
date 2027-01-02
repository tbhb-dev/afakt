// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

// ReadAuthority returns the row, or identity.ErrNoAuthority.
func (s *Store) ReadAuthority(ctx context.Context) (identity.Authority, error) {
	const query = "SELECT trust_domain, certificate, bundle_sequence FROM identity_authorities"

	var authority identity.Authority

	querier, err := s.db.Querier(ctx)
	if err == nil {
		err = querier.QueryRowContext(ctx, query).
			Scan(&authority.TrustDomain, &authority.Certificate, &authority.Sequence)
	}

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return identity.Authority{}, identity.ErrNoAuthority
	case err != nil:
		return identity.Authority{}, fmt.Errorf("read the authority: %w", err)
	default:
		return authority, nil
	}
}

// InsertAuthority writes the one row, unless there's one.
func (s *Store) InsertAuthority(
	ctx context.Context, authority identity.Authority, now time.Time,
) error {
	const query = `INSERT INTO identity_authorities
		(id, created_at, trust_domain, certificate, bundle_sequence)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (is_only) DO NOTHING`

	key, err := s.newID("authority", now)
	if err != nil {
		return err
	}

	rows, err := s.exec(ctx, query, key, s.db.TimeValue(now), authority.TrustDomain,
		authority.Certificate, authority.Sequence)

	switch {
	case err != nil:
		return fmt.Errorf("write the authority: %w", err)
	case rows == 0:
		return identity.ErrAuthorityExists
	default:
		return nil
	}
}
