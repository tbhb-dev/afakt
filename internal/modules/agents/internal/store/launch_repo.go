// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const (
	launchPrefix   = "agent_launch"
	projectPrefix  = "project"
	workloadPrefix = "workload"
	instancePrefix = "workload_instance"
	workerPrefix   = "worker"

	// running is the state of a launch without an outcome.
	running = "running"
)

// errRecord means that a stored request can't be read. The decoder's own error could
// quote the prompt.
var errRecord = errors.New("a stored agent launch can't be read")

// InsertLaunch records a launch of a task that has no workload yet, and makes it the
// task's newest. It runs in the caller's transaction, and fails without one. A new task
// comes after its first launch in that transaction, see [Store.InsertTask].
func (s Store) InsertLaunch(ctx context.Context, record agents.LaunchRecord) error {
	key, keyErr := s.db.ID(launchPrefix, record.Launch.LaunchID)
	project, projectErr := s.db.ID(projectPrefix, record.ProjectID)
	task, taskErr := s.db.ID(agentPrefix, record.AgentID)
	request, requestErr := json.Marshal(record.Launch)

	err := errors.Join(keyErr, projectErr, taskErr)
	if err != nil {
		return fmt.Errorf("insert agent launch: %w", err)
	}

	if requestErr != nil {
		return errRecord
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("insert agent launch: %w", err)
	}

	_, err = transaction.ExecContext(ctx, `INSERT INTO agent_launches
		(id, project_id, agent_task_id, request, created_at, state, traceparent)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		key, project, task, string(request), s.db.TimeValue(record.CreatedAt), running,
		database.Optional(record.TraceParent))
	if err != nil {
		return fmt.Errorf("insert agent launch: %w", err)
	}

	_, err = transaction.ExecContext(ctx, `UPDATE agent_tasks
		SET newest_agent_launch_id=$1, updated_at=`+s.db.Now()+` WHERE id=$2 AND state<>$3`,
		key, task, string(agents.TaskEnded))
	if err != nil {
		return fmt.Errorf("name the newest launch of an agent task: %w", err)
	}

	return nil
}

// LaunchForInstance reads only the two IDs of a launch bound to this exact instance. A
// launch from before tasks has no task ID and isn't found.
func (s Store) LaunchForInstance(
	ctx context.Context, projectID, instanceID string,
) (agents.LaunchIdentity, error) {
	var none agents.LaunchIdentity

	instance, instanceErr := s.db.ID(instancePrefix, instanceID)
	project, projectErr := s.db.ID(projectPrefix, projectID)

	err := errors.Join(instanceErr, projectErr)
	if err != nil {
		return none, fmt.Errorf("read launch of instance: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return none, fmt.Errorf("read launch of instance: %w", err)
	}

	var task, launch string

	err = querier.QueryRowContext(ctx, `SELECT agent_task_id, id FROM agent_launches
		WHERE workload_instance_id=$1 AND project_id=$2 AND agent_task_id IS NOT NULL`,
		instance, project).Scan(&task, &launch)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, agents.ErrLaunchNotFound
	case err != nil:
		return none, fmt.Errorf("read launch of instance: %w", err)
	}

	agentID, agentErr := s.db.PublicID(agentPrefix, task)
	launchID, launchErr := s.db.PublicID(launchPrefix, launch)

	err = errors.Join(agentErr, launchErr)
	if err != nil {
		return none, fmt.Errorf("read launch of instance: %w", err)
	}

	return agents.LaunchIdentity{AgentID: agentID, LaunchID: launchID}, nil
}

func (s Store) exec(ctx context.Context, what, statement string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	_, err = querier.ExecContext(ctx, statement, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}

// launchRow is a row of the table as the database has it.
type launchRow struct {
	request, state                              string
	workload, instance, worker, reason, message sql.NullString
	traceParent, task, continuedBy              sql.NullString
	created                                     database.Time
	exitCode, patchSize                         sql.NullInt64
	patchDigest                                 sql.NullString
	stdout, stderr                              []byte
}

// GetLaunch returns a launch of the project.
func (s Store) GetLaunch(
	ctx context.Context, projectID, launchID string,
) (agents.LaunchRecord, error) {
	var (
		none agents.LaunchRecord
		row  launchRow
	)

	key, keyErr := s.db.ID(launchPrefix, launchID)
	project, projectErr := s.db.ID(projectPrefix, projectID)

	err := errors.Join(keyErr, projectErr)
	if err != nil {
		return none, fmt.Errorf("read agent launch: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return none, fmt.Errorf("read agent launch: %w", err)
	}

	const query = `SELECT request, state, created_at, workload_id, workload_instance_id,
		worker_id, reason, message, exit_code, stdout, stderr, patch_size, patch_digest, traceparent,
		agent_task_id, continued_by_agent_launch_id
		FROM agent_launches WHERE id=$1 AND project_id=$2`

	err = querier.QueryRowContext(ctx, query, key, project).Scan(&row.request, &row.state,
		&row.created, &row.workload, &row.instance, &row.worker, &row.reason, &row.message,
		&row.exitCode, &row.stdout, &row.stderr, &row.patchSize, &row.patchDigest, &row.traceParent,
		&row.task, &row.continuedBy)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, agents.ErrLaunchNotFound
	case err != nil:
		return none, fmt.Errorf("read agent launch: %w", err)
	}

	return s.record(projectID, launchID, row)
}

func (s Store) record(
	projectID, launchID string, row launchRow,
) (agents.LaunchRecord, error) {
	var record agents.LaunchRecord

	if json.Unmarshal([]byte(row.request), &record.Launch) != nil {
		return agents.LaunchRecord{}, errRecord
	}

	record.ProjectID, record.Launch.LaunchID = projectID, launchID
	record.CreatedAt, record.TraceParent = row.created.Time, row.traceParent.String

	var workloadErr, instanceErr, workerErr, taskErr, continuedErr error

	record.AgentID, taskErr = s.publicID(agentPrefix, row.task)
	record.WorkloadID, workloadErr = s.publicID(workloadPrefix, row.workload)
	record.InstanceID, instanceErr = s.publicID(instancePrefix, row.instance)

	if row.state != running {
		result := &record.Result
		result.LaunchID, result.WorkloadID = launchID, record.WorkloadID
		result.Outcome, result.Reason = agents.Outcome(row.state), row.reason.String
		result.Message = row.message.String
		result.Stdout, result.Stderr = string(row.stdout), string(row.stderr)
		result.Worker, workerErr = s.publicID(workerPrefix, row.worker)
		result.ContinuedBy, continuedErr = s.publicID(launchPrefix, row.continuedBy)

		if row.exitCode.Valid {
			result.ExitCode = new(int(row.exitCode.Int64))
		}

		if row.patchDigest.Valid {
			result.Patch = &workloads.PatchRef{
				Size: row.patchSize.Int64, Digest: row.patchDigest.String,
			}
		}
	}

	err := errors.Join(workloadErr, instanceErr, workerErr, taskErr, continuedErr)
	if err != nil {
		return agents.LaunchRecord{}, fmt.Errorf("read agent launch: %w", err)
	}

	return record, nil
}

// publicID is the public form of an ID that a row can leave empty.
func (s Store) publicID(prefix string, stored sql.NullString) (string, error) {
	if !stored.Valid {
		return "", nil
	}

	return s.db.PublicID(prefix, stored.String)
}

// SetLaunchWorkload records the workload of a launch that hasn't ended.
func (s Store) SetLaunchWorkload(
	ctx context.Context, launchID, workloadID, instanceID string,
) error {
	key, keyErr := s.db.ID(launchPrefix, launchID)
	workload, workloadErr := s.db.ID(workloadPrefix, workloadID)
	instance, instanceErr := s.db.ID(instancePrefix, instanceID)

	err := errors.Join(keyErr, workloadErr, instanceErr)
	if err != nil {
		return fmt.Errorf("record the workload of an agent launch: %w", err)
	}

	return s.exec(ctx, "record the workload of an agent launch", `UPDATE agent_launches
		SET workload_id=$1, workload_instance_id=$2 WHERE id=$3 AND state=$4`,
		workload, instance, key, running)
}

// EndLaunch records the result of a launch that hasn't ended. The first result stays,
// and only the call that records it returns true.
func (s Store) EndLaunch(ctx context.Context, result agents.Result) (bool, error) {
	key, keyErr := s.db.ID(launchPrefix, result.LaunchID)
	worker, workerErr := s.db.OptionalID(workerPrefix, result.Worker)

	err := errors.Join(keyErr, workerErr)
	if err != nil {
		return false, fmt.Errorf("end agent launch: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return false, fmt.Errorf("end agent launch: %w", err)
	}

	var exitCode sql.NullInt64
	if result.ExitCode != nil {
		exitCode = sql.NullInt64{Int64: int64(*result.ExitCode), Valid: true}
	}

	var (
		patchSize   sql.NullInt64
		patchDigest sql.NullString
	)

	if result.Patch != nil {
		patchSize = sql.NullInt64{Int64: result.Patch.Size, Valid: true}
		patchDigest = database.Optional(result.Patch.Digest)
	}

	// The output is bytes, because a harness can write any byte.
	err = database.WriteOne(querier.QueryRowContext(ctx, `UPDATE agent_launches
		SET state=$1, reason=$2, message=$3, worker_id=$4, exit_code=$5, stdout=$6, stderr=$7,
		ended_at=$8, patch_size=$9, patch_digest=$10
		WHERE id=$11 AND state=$12 RETURNING id`,
		string(result.Outcome), database.Optional(result.Reason), database.Optional(result.Message),
		worker, exitCode, []byte(result.Stdout), []byte(result.Stderr),
		s.db.TimeValue(time.Now()), patchSize, patchDigest, key, running),
		sql.ErrNoRows)

	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return err == nil, nil
	}

	return false, fmt.Errorf("end agent launch: %w", err)
}

// UnendedLaunches returns the IDs of the project's launches without a result, the
// oldest first.
func (s Store) UnendedLaunches(ctx context.Context, projectID string) ([]string, error) {
	project, err := s.db.ID(projectPrefix, projectID)
	if err != nil {
		return nil, fmt.Errorf("list agent launches: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list agent launches: %w", err)
	}

	rows, err := querier.QueryContext(ctx, `SELECT id FROM agent_launches
		WHERE project_id=$1 AND state='running' ORDER BY id`, project)
	if err != nil {
		return nil, fmt.Errorf("list agent launches: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var launches []string

	for rows.Next() {
		var key, launchID string

		err = rows.Scan(&key)
		if err == nil {
			launchID, err = s.db.PublicID(launchPrefix, key)
		}

		if err != nil {
			return nil, fmt.Errorf("list agent launches: %w", err)
		}

		launches = append(launches, launchID)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list agent launches: %w", err)
	}

	return launches, nil
}
