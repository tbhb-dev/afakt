// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package events writes the outbox and the history of records, in the
// transaction of the module that changes a record. SQL for those two tables is
// in this package alone, and [Migrations] creates them.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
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

// RecordChange adds the history row of a change and the outbox row of its event,
// in the transaction that the module of handle has open, which is the one that changes the
// record. Without one, it writes nothing and returns an error. Any other error
// rolls the whole transaction back, also when the caller handles it, so that no
// record, revision, or event commits without the others.
func RecordChange(ctx context.Context, handle *database.Handle, change history.Change) error {
	transaction, err := handle.Tx(ctx)
	if err != nil {
		return fmt.Errorf("record change: %w", err)
	}

	// This joins the open transaction, which an error from a nested call ends.
	return handle.InTx(ctx, func(ctx context.Context) error {
		err := change.Check()
		if err != nil {
			return fmt.Errorf("record change: %w", err)
		}

		// The column and the event have the same time, as far as the databases keep it.
		change.HappenedAt = change.HappenedAt.UTC().Truncate(time.Microsecond)

		err = insertRevision(ctx, handle, transaction, change)
		if err != nil {
			return err
		}

		return insertMessage(ctx, transaction, change)
	})
}

func insertRevision(
	ctx context.Context,
	handle *database.Handle,
	transaction database.Querier,
	change history.Change,
) error {
	const prefix = "record_revision"

	key, keyErr := handle.ID(prefix, typeid.New(prefix, time.Now(), idbytes.New()))
	project, projectErr := handle.OptionalID(history.Project.IDPrefix(), change.ProjectID)
	record, recordErr := handle.ID(change.Kind.IDPrefix(), change.RecordID)
	actor, actorErr := handle.OptionalID(string(change.Actor.Kind), change.Actor.ID)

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
		handle.TimeValue(change.HappenedAt),
		database.Optional(change.Reason),
		string(fields),
		database.Optional(change.SourceURL),
	)
	if err != nil {
		return fmt.Errorf("write revision: %w", err)
	}

	return nil
}

func insertMessage(
	ctx context.Context,
	transaction database.Querier,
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
