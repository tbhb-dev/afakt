// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// AppendSecretAudit adds an entry. No method changes or removes one.
func (s Store) AppendSecretAudit(ctx context.Context, entry secret.AuditEntry) error {
	key, keyErr := s.database.ID("secret", entry.SecretID)
	grant, grantErr := s.database.OptionalID("grant", entry.GrantID)
	launch, launchErr := s.database.OptionalID("agent_launch", entry.LaunchID)

	err := errors.Join(keyErr, grantErr, launchErr)
	if err != nil {
		return fmt.Errorf("prepare audit entry: %w", err)
	}

	const query = `INSERT INTO secret_audit_events
		(event, secret_id, version, actor, grant_id, part, purpose, launch_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

	_, err = s.database.DB.ExecContext(
		ctx,
		query,
		entry.Event,
		key,
		entry.Version,
		dialect.Optional(entry.Actor),
		grant,
		dialect.Optional(entry.Part),
		dialect.Optional(entry.Purpose),
		launch,
	)
	if err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}

	return nil
}

// HasSecretCreation reports whether the log has a secret.Created entry for the ID.
func (s Store) HasSecretCreation(ctx context.Context, secretID string) (bool, error) {
	key, err := s.database.ID("secret", secretID)
	if err != nil {
		return false, err
	}

	var found bool

	const query = `SELECT EXISTS
		(SELECT 1 FROM secret_audit_events WHERE secret_id=$1 AND event=$2)`

	err = s.database.DB.QueryRowContext(ctx, query, key, secret.Created).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	return found, nil
}

// ReadSecretAudit returns the entries in the order in which they were written.
func (s Store) ReadSecretAudit(
	ctx context.Context, query secret.AuditQuery,
) ([]secret.AuditRecord, error) {
	var (
		conditions []string
		values     []any
	)

	where := func(condition string, value any) {
		values = append(values, value)
		conditions = append(conditions, condition+"$"+strconv.Itoa(len(values)))
	}

	if query.SecretID != "" {
		key, err := s.database.ID("secret", query.SecretID)
		if err != nil {
			return nil, err
		}

		where("secret_id=", key)
	}

	if !query.From.IsZero() {
		where("created_at>=", s.database.TimeValue(query.From))
	}

	if !query.Until.IsZero() {
		where("created_at<", s.database.TimeValue(query.Until))
	}

	statement := `SELECT event, secret_id, version, actor, grant_id, part, purpose, launch_id,
		created_at FROM secret_audit_events`
	if len(conditions) > 0 {
		statement += " WHERE " + strings.Join(conditions, " AND ")
	}

	// The plus keeps SQLite from walking the whole table in order instead of
	// finding the rows through the index of a condition.
	rows, err := s.database.DB.QueryContext(ctx, statement+" ORDER BY +sequence", values...)
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	return s.scanAudit(rows)
}

func (s Store) scanAudit(rows *sql.Rows) ([]secret.AuditRecord, error) {
	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []secret.AuditRecord

	for rows.Next() {
		var (
			record                              secret.AuditRecord
			key                                 string
			actor, grant, part, purpose, launch sql.NullString
			created                             dialect.Time
		)

		err := rows.Scan(&record.Event, &key, &record.Version, &actor, &grant, &part, &purpose,
			&launch, &created)
		if err != nil {
			return nil, fmt.Errorf("read audit entry: %w", err)
		}

		var keyErr, grantErr, launchErr error

		record.SecretID, keyErr = s.database.PublicID("secret", key)
		if grant.Valid {
			record.GrantID, grantErr = s.database.PublicID("grant", grant.String)
		}

		if launch.Valid {
			record.LaunchID, launchErr = s.database.PublicID("agent_launch", launch.String)
		}

		err = errors.Join(keyErr, grantErr, launchErr)
		if err != nil {
			return nil, fmt.Errorf("read audit entry: %w", err)
		}

		record.Actor, record.Part, record.Purpose = actor.String, part.String, purpose.String
		record.At = created.Time
		records = append(records, record)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	return records, nil
}
