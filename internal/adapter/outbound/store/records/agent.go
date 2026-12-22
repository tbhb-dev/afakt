// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// ErrConflict means the record changed during the write.
var ErrConflict = errors.New("agent record changed")

func (s Store) read(ctx context.Context, recordID, kind string, value any) (string, error) {
	var body string

	query := s.db.QueryRowContext
	if s.tx != nil {
		query = s.tx.QueryRowContext
	}

	err := query(ctx, "SELECT body FROM agent_records WHERE id=$1 AND kind=$2", recordID, kind).
		Scan(&body)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", kind, err)
	}

	err = json.Unmarshal([]byte(body), value)
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", kind, err)
	}

	return body, nil
}

// Outbox returns the first event after a sequence number.
func (s Store) Outbox(ctx context.Context, after int64) (port.Change, error) {
	var event port.Change

	const query = "SELECT seq,record_id,kind,project,body FROM outbox WHERE seq>$1 ORDER BY seq LIMIT 1"

	err := s.db.QueryRowContext(ctx, query, after).
		Scan(&event.Seq, &event.RecordID, &event.Kind, &event.Project, &event.Body)
	if err != nil {
		return event, fmt.Errorf("read outbox: %w", err)
	}

	return event, nil
}

func save[T any](
	ctx context.Context,
	store Store,
	kind string,
	recordID, project *string,
	value *T,
	check func(T, *T) error,
) error {
	var previous string

	if *project == "" {
		*project = "default"
	}

	if *recordID == "" {
		*recordID = newID(kind)
	} else {
		var (
			old T
			err error
		)

		previous, err = store.read(ctx, *recordID, kind, &old)
		if err != nil {
			return err
		}

		if check != nil {
			err = check(old, value)
		}

		if err != nil {
			return err
		}
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode record: %w", err)
	}

	if string(encoded) == previous {
		return nil
	}

	return store.write(
		ctx,
		port.Change{
			Seq:      0,
			RecordID: *recordID,
			Kind:     kind,
			Project:  *project,
			Body:     string(encoded),
		},
		previous,
	)
}

func (s Store) write(ctx context.Context, event port.Change, previous string) error {
	if s.tx != nil {
		return writeChange(ctx, s.tx, event, previous)
	}

	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write: %w", err)
	}

	defer func() { _ = transaction.Rollback() }()

	err = writeChange(ctx, transaction, event, previous)
	if err != nil {
		return err
	}

	return errors.Join(transaction.Commit())
}

func writeChange(
	ctx context.Context,
	transaction *sql.Tx,
	event port.Change,
	previous string,
) error {
	const (
		insert = "INSERT INTO agent_records (id,kind,project,body) VALUES ($1,$2,$3,$4)"
		update = "UPDATE agent_records SET body=$4 WHERE id=$1 AND kind=$2 AND project=$3 AND body=$5"
	)

	args := []any{event.RecordID, event.Kind, event.Project, event.Body}

	query := insert
	if previous != "" {
		query = update

		args = append(args, previous)
	}

	result, err := transaction.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("write record: %w", err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count writes: %w", err)
	}

	if count == 0 {
		return ErrConflict
	}

	const enqueue = "INSERT INTO outbox (record_id,kind,project,body) VALUES ($1,$2,$3,$4)"

	_, err = transaction.ExecContext(
		ctx,
		enqueue,
		event.RecordID,
		event.Kind,
		event.Project,
		event.Body,
	)
	if err != nil {
		return fmt.Errorf("enqueue change: %w", err)
	}

	return nil
}

// Request loads a record by TypeID.
func (s Store) Request(ctx context.Context, id string) (execution.LaunchRequest, error) {
	var value execution.LaunchRequest

	_, err := s.read(ctx, id, "alr", &value)

	return value, err
}

// SaveRequest persists the record and its outbox event together.
func (s Store) SaveRequest(
	ctx context.Context,
	value execution.LaunchRequest,
) (execution.LaunchRequest, error) {
	err := save(ctx, s, "alr", &value.ID, &value.Project, &value, nil)

	return value, err
}

// Launch loads a record by TypeID.
func (s Store) Launch(ctx context.Context, id string) (execution.AgentLaunch, error) {
	var value execution.AgentLaunch

	_, err := s.read(ctx, id, "al", &value)

	return value, err
}

// SaveLaunch persists the record and its outbox event together.
func (s Store) SaveLaunch(
	ctx context.Context,
	value execution.AgentLaunch,
) (execution.AgentLaunch, error) {
	if value.ID == "" {
		if value.Phase != "" && value.Phase != execution.Queued {
			return execution.AgentLaunch{}, execution.ErrTransition
		}

		value.Phase = execution.Queued
	}

	err := save(ctx, s, "al", &value.ID, &value.Project, &value, checkLaunch)

	return value, err
}

// Workload loads a record by TypeID.
func (s Store) Workload(ctx context.Context, id string) (execution.Workload, error) {
	var value execution.Workload

	_, err := s.read(ctx, id, "workload", &value)

	return value, err
}

// SaveWorkload persists the record and its outbox event together.
func (s Store) SaveWorkload(
	ctx context.Context,
	value execution.Workload,
) (execution.Workload, error) {
	value.Type = execution.Agent

	err := save(ctx, s, "workload", &value.ID, &value.Project, &value, checkWorkload)

	return value, err
}

// Profile loads a record by TypeID.
func (s Store) Profile(ctx context.Context, id string) (llm.CredentialProfile, error) {
	var value llm.CredentialProfile

	_, err := s.read(ctx, id, "cp", &value)

	return value, err
}

// SaveProfile persists the record and its outbox event together.
func (s Store) SaveProfile(
	ctx context.Context,
	value llm.CredentialProfile,
) (llm.CredentialProfile, error) {
	err := save(ctx, s, "cp", &value.ID, &value.Project, &value, keepBlock)

	return value, err
}

func checkLaunch(old execution.AgentLaunch, value *execution.AgentLaunch) error {
	if old.Phase == value.Phase {
		return nil
	}

	_, err := old.Transition(value.Phase)
	if err != nil {
		return fmt.Errorf("update launch: %w", err)
	}

	return nil
}

func keepBlock(old llm.CredentialProfile, value *llm.CredentialProfile) error {
	if old.BlockedUntil.After(value.BlockedUntil) {
		value.BlockedUntil = old.BlockedUntil
	}

	return nil
}

func checkWorkload(old execution.Workload, next *execution.Workload) error {
	if old.Released || next.Generation < old.Generation || next.Generation > old.Generation+1 {
		return ErrConflict
	}

	if next.Releasing && old.Workspace.Busy {
		return ErrConflict
	}

	if old.Releasing && (!next.Releasing || next.Workspace.Busy) {
		return ErrConflict
	}

	return checkChain(old, *next)
}

func checkChain(old, next execution.Workload) error {
	if slices.Equal(old.LaunchIDs, next.LaunchIDs) {
		return nil
	}

	if old.Workspace.Busy || old.Releasing || !next.Workspace.Busy ||
		len(next.LaunchIDs) != len(old.LaunchIDs)+1 ||
		!slices.Equal(old.LaunchIDs, next.LaunchIDs[:len(old.LaunchIDs)]) {
		return ErrConflict
	}

	return nil
}

// WithOwnership serializes decisions across worker processes, including reads
// of absent reservations. A serialization failure leaves no partial outbox.
func (s Store) WithOwnership(ctx context.Context, change func(port.Ownership) error) error {
	transaction, err := s.db.BeginTx(
		ctx,
		&sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: false},
	)
	if err != nil {
		return fmt.Errorf("begin ownership: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	s.tx = transaction

	var snapshot port.Ownership

	snapshot.Store = s

	snapshot.Launches, err = inventory[execution.AgentLaunch](ctx, transaction, "al")
	if err == nil {
		snapshot.Workloads, err = inventory[execution.Workload](ctx, transaction, "workload")
	}

	if err == nil {
		err = change(snapshot)
	}

	if err == nil {
		err = transaction.Commit()
	}

	return errors.Join(err)
}

func inventory[T any](ctx context.Context, tx *sql.Tx, kind string) ([]T, error) {
	rows, err := tx.QueryContext(ctx, "SELECT body FROM agent_records WHERE kind=$1", kind)
	if err != nil {
		return nil, errors.Join(err)
	}
	defer func() { _ = rows.Close() }()

	var values []T

	for rows.Next() {
		var (
			data  string
			value T
		)

		err = rows.Scan(&data)
		if err == nil {
			err = json.Unmarshal([]byte(data), &value)
		}

		if err != nil {
			return nil, errors.Join(err)
		}

		values = append(values, value)
	}

	return values, errors.Join(rows.Err())
}
