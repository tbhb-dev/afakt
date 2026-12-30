// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// changeEvent is the CloudEvents document of a change.
type changeEvent struct {
	SpecVersion  string     `json:"specversion"`
	ID           string     `json:"id"`
	Source       string     `json:"source"`
	Type         string     `json:"type"`
	Time         time.Time  `json:"time"`
	AfaktProject string     `json:"afaktproject,omitempty"`
	Data         changeData `json:"data"`
}

type changeData struct {
	Kind     history.Kind `json:"kind"`
	ID       string       `json:"id"`
	Revision uint64       `json:"revision"`
}

// recordChange adds the history row of a change and the outbox row of its event,
// in the transaction that changes the record. No other code writes to either
// table. It never uses the pool, because SQLite has only one connection.
func (s Store) recordChange(ctx context.Context, transaction *sql.Tx, change history.Change) error {
	err := change.Check()
	if err != nil {
		return fmt.Errorf("record change: %w", err)
	}

	// The column and the event have the same time, as far as the databases keep it.
	change.HappenedAt = change.HappenedAt.UTC().Truncate(time.Microsecond)

	err = s.insertRevision(ctx, transaction, change)
	if err != nil {
		return err
	}

	return s.insertMessage(ctx, transaction, change)
}

func (s Store) insertRevision(
	ctx context.Context,
	transaction *sql.Tx,
	change history.Change,
) error {
	const prefix = "record_revision"

	key, keyErr := s.database.ID(prefix, typeid.New(prefix, time.Now(), idbytes.New()))
	project, projectErr := s.database.OptionalID(history.Project.IDPrefix(), change.ProjectID)
	record, recordErr := s.database.ID(change.Kind.IDPrefix(), change.RecordID)
	actor, actorErr := s.database.OptionalID(string(change.Actor.Kind), change.Actor.ID)

	values := map[string]string{}
	for _, field := range change.Fields {
		values[field.Name] = field.Value
	}

	fields, fieldsErr := json.Marshal(values)

	err := errors.Join(keyErr, projectErr, recordErr, actorErr, fieldsErr)
	if err != nil {
		return fmt.Errorf("prepare revision: %w", err)
	}

	const query = `INSERT INTO record_revisions
		(id, project_id, record_kind, record_id, revision, actor_kind, actor_id,
		happened_at, reason, changed_fields, source_url)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`

	_, err = transaction.ExecContext(
		ctx,
		query,
		key,
		project,
		change.Kind,
		record,
		change.Revision,
		change.Actor.Kind,
		actor,
		s.database.TimeValue(change.HappenedAt),
		dialect.Optional(change.Reason),
		string(fields),
		dialect.Optional(change.SourceURL),
	)
	if err != nil {
		return fmt.Errorf("write revision: %w", err)
	}

	return nil
}

func (s Store) insertMessage(
	ctx context.Context,
	transaction *sql.Tx,
	change history.Change,
) error {
	// Both databases keep this ID as a plain UUID.
	identifier, idErr := typeid.UUID("message", typeid.Suffix(time.Now(), idbytes.New()))
	document, documentErr := json.Marshal(changeEvent{
		SpecVersion: "1.0", ID: identifier, Source: "urn:afakt:server", Type: change.EventType(),
		Time: change.HappenedAt, AfaktProject: change.ProjectID,
		Data: changeData{Kind: change.Kind, ID: change.RecordID, Revision: change.Revision},
	})

	err := errors.Join(idErr, documentErr)
	if err != nil {
		return fmt.Errorf("prepare event: %w", err)
	}

	const query = "INSERT INTO outbox_messages (id, subject, event_document) VALUES ($1,$2,$3)"

	_, err = transaction.ExecContext(ctx, query, identifier, change.Subject(), string(document))
	if err != nil {
		return fmt.Errorf("write event: %w", err)
	}

	return nil
}
