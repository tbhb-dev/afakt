// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const agentPrefix = "agent"

// InsertTask records a queued task with its first launch, which [Store.InsertLaunch] has
// recorded. It runs in the caller's transaction, and fails without one.
func (s Store) InsertTask(ctx context.Context, task agents.Task) error {
	key, keyErr := s.db.ID(agentPrefix, task.AgentID)
	project, projectErr := s.db.ID(projectPrefix, task.ProjectID)
	launch, launchErr := s.db.ID(launchPrefix, task.LaunchID)

	err := errors.Join(keyErr, projectErr, launchErr)
	if err != nil {
		return fmt.Errorf("insert agent task: %w", err)
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("insert agent task: %w", err)
	}

	created := s.db.TimeValue(task.CreatedAt)

	_, err = transaction.ExecContext(ctx, `INSERT INTO agent_tasks
		(id, project_id, newest_agent_launch_id, state, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		key, project, launch, string(agents.TaskQueued), created, created)
	if err != nil {
		return fmt.Errorf("insert agent task: %w", err)
	}

	return nil
}

// GetTask returns a task of the project, or [agents.ErrTaskNotFound].
func (s Store) GetTask(ctx context.Context, projectID, agentID string) (agents.Task, error) {
	var (
		none, task      agents.Task
		launch          string
		outcome, reason sql.NullString
		created, ended  database.Time
	)

	task.AgentID, task.ProjectID = agentID, projectID

	key, keyErr := s.db.ID(agentPrefix, agentID)
	project, projectErr := s.db.ID(projectPrefix, projectID)

	err := errors.Join(keyErr, projectErr)
	if err != nil {
		return none, fmt.Errorf("read agent task: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return none, fmt.Errorf("read agent task: %w", err)
	}

	const query = `SELECT newest_agent_launch_id, state, created_at, outcome, reason,
		exit_code, ended_at FROM agent_tasks WHERE id=$1 AND project_id=$2`

	err = querier.QueryRowContext(ctx, query, key, project).Scan(&launch, &task.State,
		&created, &outcome, &reason, &task.ExitCode, &ended)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, agents.ErrTaskNotFound
	case err != nil:
		return none, fmt.Errorf("read agent task: %w", err)
	}

	task.LaunchID, err = s.db.PublicID(launchPrefix, launch)
	if err != nil {
		return none, fmt.Errorf("read agent task: %w", err)
	}

	task.CreatedAt, task.EndedAt = created.Time, ended.Time
	task.Outcome, task.Reason = agents.Outcome(outcome.String), reason.String

	return task, nil
}

// EndTask ends the task whose newest launch is end's, in the caller's transaction, and
// fails without one. It returns true only for the call that ended the task. Otherwise,
// no open task has that launch as its newest, and nothing changes.
func (s Store) EndTask(ctx context.Context, end agents.TaskEnd) (bool, error) {
	launch, err := s.db.ID(launchPrefix, end.LaunchID)
	if err != nil {
		return false, fmt.Errorf("end agent task: %w", err)
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return false, fmt.Errorf("end agent task: %w", err)
	}

	// On PostgreSQL, a second end waits for the first one's transaction, and then
	// finds no task that's still open.
	statement := `UPDATE agent_tasks SET state=$1, outcome=$2, reason=$3, exit_code=$4,
		ended_at=` + s.db.Now() + `, updated_at=` + s.db.Now() + `
		WHERE newest_agent_launch_id=$5 AND state<>$1 RETURNING id`

	err = database.WriteOne(transaction.QueryRowContext(ctx, statement, string(agents.TaskEnded),
		string(end.Outcome), database.Optional(end.Reason), end.ExitCode, launch), sql.ErrNoRows)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("end agent task: %w", err)
	}

	return true, nil
}

// InsertSubmitKey records an idempotency key for a new task and its first launch in the
// caller's transaction, replacing any expired row for that key. It returns false when an
// active row already exists.
func (s Store) InsertSubmitKey(ctx context.Context, replay agents.SubmitReplay) (bool, error) {
	project, projectErr := s.db.ID(projectPrefix, replay.ProjectID)
	task, taskErr := s.db.ID(agentPrefix, replay.Submitted.AgentID)
	launch, launchErr := s.db.ID(launchPrefix, replay.Submitted.LaunchID)

	err := errors.Join(projectErr, taskErr, launchErr)
	if err != nil {
		return false, fmt.Errorf("insert agent submit key: %w", err)
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return false, fmt.Errorf("insert agent submit key: %w", err)
	}

	now := s.db.TimeValue(replay.CreatedAt)

	_, err = transaction.ExecContext(ctx, `DELETE FROM agent_submit_keys WHERE project_id=$1
		AND caller=$2 AND idempotency_key=$3 AND expires_at<=$4`,
		project, replay.Caller, replay.Key, now)
	if err != nil {
		return false, fmt.Errorf("expire agent submit key: %w", err)
	}

	err = database.WriteOne(transaction.QueryRowContext(ctx, `INSERT INTO agent_submit_keys
		(project_id,caller,idempotency_key,request_digest,agent_task_id,agent_launch_id,
		created_at,expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (project_id,caller,idempotency_key) DO NOTHING RETURNING agent_task_id`,
		project, replay.Caller, replay.Key, replay.RequestDigest, task, launch,
		now, s.db.TimeValue(replay.ExpiresAt)), sql.ErrNoRows)
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return err == nil, nil
	}

	return false, fmt.Errorf("insert agent submit key: %w", err)
}

// GetSubmitKey returns the active replay record at now, or [agents.ErrSubmitKeyNotFound].
func (s Store) GetSubmitKey(
	ctx context.Context, projectID, caller, key string, now time.Time,
) (agents.SubmitReplay, error) {
	var none, replay agents.SubmitReplay

	var task, launch string

	project, err := s.db.ID(projectPrefix, projectID)
	if err != nil {
		return none, fmt.Errorf("read agent submit key: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return none, fmt.Errorf("read agent submit key: %w", err)
	}

	const query = `SELECT request_digest,agent_task_id,agent_launch_id FROM agent_submit_keys
		WHERE project_id=$1 AND caller=$2 AND idempotency_key=$3 AND expires_at>$4`

	err = querier.QueryRowContext(ctx, query, project, caller, key, s.db.TimeValue(now)).
		Scan(&replay.RequestDigest, &task, &launch)
	if errors.Is(err, sql.ErrNoRows) {
		return none, agents.ErrSubmitKeyNotFound
	}

	if err != nil {
		return none, fmt.Errorf("read agent submit key: %w", err)
	}

	agentID, taskErr := s.db.PublicID(agentPrefix, task)
	launchID, launchErr := s.db.PublicID(launchPrefix, launch)
	replay.ProjectID, replay.Caller, replay.Key = projectID, caller, key
	replay.Submitted = agents.Submitted{AgentID: agentID, LaunchID: launchID}

	err = errors.Join(taskErr, launchErr)
	if err != nil {
		return none, fmt.Errorf("read agent submit key: %w", err)
	}

	return replay, nil
}
