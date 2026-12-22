// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// InsertExec records a starting command under the current workload lease.
func (s Store) InsertExec(ctx context.Context, owner workload.Owner, record workload.Exec) error {
	if owner.WorkloadID != record.WorkloadID {
		return workload.ErrStaleGeneration
	}

	key, keyErr := s.databaseID("workload_exec", record.ID)
	parent, parentErr := s.databaseID("workload", owner.WorkloadID)
	launch, launchErr := s.optionalDatabaseID("agent_launch", record.AgentLaunchID)
	debug, debugErr := s.optionalDatabaseID("debug_container", record.DebugContainerID)

	err := errors.Join(keyErr, parentErr, launchErr, debugErr)
	if err != nil {
		return err
	}

	query := `INSERT INTO workload_execs
		(id,workload_id,agent_launch_id,container,debug_container_id,state,spec_document,trace_id)
		SELECT $1,id,$2,$3,$4,'starting',$5,NULLIF($6,'') FROM workloads WHERE id=$7 AND lease_generation=$8
		AND state NOT IN ('released','lost')` + s.lockParent() + ` RETURNING id`

	return execWrite(s.connection().QueryRowContext(ctx, query,
		key, launch, record.Container, debug, record.SpecDocument, record.TraceID, parent, owner.Generation),
	)
}

// ReadExec retrieves an exec and its last reported outcome.
func (s Store) ReadExec(ctx context.Context, identifier string) (workload.Exec, error) {
	var record workload.Exec

	key, err := s.databaseID("workload_exec", identifier)
	if err != nil {
		return record, err
	}

	var (
		storedID, parent        string
		launch, debug           sql.NullString
		created, updated, ended instant
	)

	const query = `SELECT id,workload_id,agent_launch_id,container,debug_container_id,state,spec_document,
		exit_code,COALESCE(exit_signal,''),COALESCE(reason,''),COALESCE(trace_id,''),created_at,updated_at,ended_at
		FROM workload_execs WHERE id=$1`

	outcome := &record.Outcome

	err = s.connection().QueryRowContext(ctx, query, key).Scan(
		&storedID, &parent, &launch, &record.Container, &debug, &outcome.State, &record.SpecDocument,
		&outcome.ExitCode, &outcome.ExitSignal, &outcome.Reason, &record.TraceID, &created, &updated, &ended,
	)
	if err != nil {
		return record, fmt.Errorf("read exec: %w", err)
	}

	var parentErr, launchErr, debugErr error

	record.ID, err = s.publicID("workload_exec", storedID)
	record.WorkloadID, parentErr = s.publicID("workload", parent)
	record.AgentLaunchID, launchErr = s.optionalPublicID("agent_launch", launch)
	record.DebugContainerID, debugErr = s.optionalPublicID("debug_container", debug)
	record.CreatedAt, record.UpdatedAt, record.EndedAt = time.Time(
		created,
	), time.Time(
		updated,
	), time.Time(
		ended,
	)

	return record, errors.Join(err, parentErr, launchErr, debugErr)
}

// UpdateExecState guards the expected exec state and the workload lease.
// Terminal outcomes are immutable, even if the worker retries the report.
func (s Store) UpdateExecState(ctx context.Context, owner workload.Owner, identifier string,
	from workload.ExecState, next workload.ExecOutcome,
) error {
	if !from.CanTransition(next.State) {
		return workload.ErrTransition
	}

	key, keyErr := s.databaseID("workload_exec", identifier)
	parent, parentErr := s.databaseID("workload", owner.WorkloadID)

	err := errors.Join(keyErr, parentErr)
	if err != nil {
		return err
	}

	query := `UPDATE workload_execs SET state=$1, exit_code=$2, exit_signal=NULLIF($3,''), reason=NULLIF($4,''),
		updated_at=` + s.now() + `, ended_at=CASE WHEN $1 IN ('exited','failed','lost') THEN ` + s.now() + ` ELSE NULL END
		WHERE id=$5 AND state=$6 AND workload_id IN (SELECT id FROM workloads WHERE id=$7 AND lease_generation=$8` +
		s.lockParent() + `) RETURNING id`

	return execWrite(s.connection().QueryRowContext(ctx, query, next.State, next.ExitCode,
		next.ExitSignal, next.Reason, key, from, parent, owner.Generation))
}

func (s Store) lockParent() string {
	if s.postgres {
		return " FOR UPDATE"
	}

	// SQLite obtains its write lock before reading rows for the statement.
	return ""
}

func execWrite(row *sql.Row) error {
	var key string

	err := row.Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return workload.ErrStaleGeneration
	}

	return errors.Join(err)
}

//nolint:nilnil // A missing optional reference is SQL NULL.
func (s Store) optionalDatabaseID(prefix, id string) (any, error) {
	if id == "" {
		return nil, nil
	}

	return s.databaseID(prefix, id)
}

func (s Store) optionalPublicID(prefix string, id sql.NullString) (string, error) {
	if !id.Valid {
		return "", nil
	}

	return s.publicID(prefix, id.String)
}

var errTimestamp = errors.New("unexpected timestamp type")

// instant scans the timestamp formats used by the two SQL dialects.
type instant time.Time

func (i *instant) Scan(value any) error {
	switch value := value.(type) {
	case nil:
		*i = instant(time.Time{})
	case time.Time:
		*i = instant(value.UTC())
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, value)
		*i = instant(parsed)

		return errors.Join(err)
	default:
		return fmt.Errorf("%w: %T", errTimestamp, value)
	}

	return nil
}
