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
	"go.tbhb.dev/afakt/internal/platform/database"
)

// ListCertificate writes a certificate's entry and deletes the entries that ended before
// now, in one transaction.
func (s *Store) ListCertificate(
	ctx context.Context, entry identity.ListedCertificate, now time.Time,
) error {
	const insert = `INSERT INTO identity_certificates
		(id, created_at, serial_number, subject_id, key_sha256, valid_until)
		VALUES ($1,$2,$3,$4,$5,$6)`

	key, err := s.newID("certificate", now)
	if err != nil {
		return err
	}

	err = s.db.InTx(ctx, func(ctx context.Context) error {
		_, err := s.exec(ctx, "DELETE FROM identity_certificates WHERE valid_until < $1",
			s.db.TimeValue(now))
		if err != nil {
			return err
		}

		_, err = s.exec(ctx, insert, key, s.db.TimeValue(now), entry.Serial, entry.SubjectID,
			entry.KeySHA256, s.db.TimeValue(entry.ValidUntil))

		return err
	})
	if err != nil {
		return fmt.Errorf("write a certificate's entry: %w", err)
	}

	return nil
}

// ReadCertificate returns the entry of a serial number, or identity.ErrCertificateUnknown.
func (s *Store) ReadCertificate(
	ctx context.Context, serial string,
) (identity.ListedCertificate, error) {
	const query = `SELECT serial_number, subject_id, key_sha256, valid_until
		FROM identity_certificates WHERE serial_number=$1`

	var (
		entry identity.ListedCertificate
		until database.Time
	)

	querier, err := s.db.Querier(ctx)
	if err == nil {
		err = querier.QueryRowContext(ctx, query, serial).
			Scan(&entry.Serial, &entry.SubjectID, &entry.KeySHA256, &until)
	}

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return identity.ListedCertificate{}, identity.ErrCertificateUnknown
	case err != nil:
		return identity.ListedCertificate{}, fmt.Errorf("read a certificate's entry: %w", err)
	default:
		entry.ValidUntil = until.Time

		return entry, nil
	}
}

// DeleteSubjectCertificates deletes all entries of one subject.
func (s *Store) DeleteSubjectCertificates(ctx context.Context, subjectID string) error {
	_, err := s.exec(ctx, "DELETE FROM identity_certificates WHERE subject_id=$1", subjectID)
	if err != nil {
		return fmt.Errorf("delete a subject's entries: %w", err)
	}

	return nil
}
