// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var (
	errUnknownKind = errors.New("unknown audit action kind")
	errEmptyAction = errors.New("audit action name is empty")
)

const insertAuditQuery = `INSERT INTO secret_audit_events
	(event, secret_id, version, actor, grant_id, part, purpose, launch_id)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

// Write stores record according to record.Action.Kind. No method changes or removes an
// entry once written.
func (s Store) Write(ctx context.Context, record audit.Record) error {
	values, err := s.prepareValues(record)
	if err != nil {
		return err
	}

	switch record.Action.Kind {
	case audit.Change:
		querier, qErr := database.ForAudit(ctx)
		if qErr != nil {
			return fmt.Errorf("prepare audit entry: %w", qErr)
		}

		return execInsert(ctx, querier, values)
	case audit.HandOver, audit.Act:
		return s.db.InTx(ctx, func(txCtx context.Context) error {
			querier, qErr := s.db.Querier(txCtx)
			if qErr != nil {
				return fmt.Errorf("prepare audit entry: %w", qErr)
			}

			return execInsert(txCtx, querier, values)
		})
	case audit.After:
		querier, qErr := s.db.Querier(ctx)
		if qErr != nil {
			return fmt.Errorf("prepare audit entry: %w", qErr)
		}

		return execInsert(ctx, querier, values)
	default:
		return fmt.Errorf("%w: %q", errUnknownKind, record.Action.Kind)
	}
}

func (s Store) prepareValues(record audit.Record) ([]any, error) {
	if record.Action.Name == "" {
		return nil, errEmptyAction
	}

	key, keyErr := s.db.ID("secret", record.SecretID)
	grant, grantErr := s.db.OptionalID("grant", record.GrantID)
	launch, launchErr := s.db.OptionalID("agent_launch", record.LaunchID)

	err := errors.Join(keyErr, grantErr, launchErr)
	if err != nil {
		return nil, fmt.Errorf("prepare audit entry: %w", err)
	}

	return []any{
		record.Action.Name,
		key,
		record.Version,
		database.Optional(record.Actor),
		grant,
		database.Optional(record.Part),
		database.Optional(record.Purpose),
		launch,
	}, nil
}

func execInsert(ctx context.Context, querier database.Querier, values []any) error {
	_, err := querier.ExecContext(ctx, insertAuditQuery, values...)
	if err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}

	return nil
}

// Has reports whether the log has a record of action for secretID.
func (s Store) Has(ctx context.Context, action audit.Action, secretID string) (bool, error) {
	if action.Name == "" {
		return false, errEmptyAction
	}

	key, err := s.db.ID("secret", secretID)
	if err != nil {
		return false, err
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	var found bool

	const query = `SELECT EXISTS
		(SELECT 1 FROM secret_audit_events WHERE secret_id=$1 AND event=$2)`

	err = querier.QueryRowContext(ctx, query, key, action.Name).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	return found, nil
}
