// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const agentPrefix = "agent"

// InsertTask records a queued task with its first launch, which the database has
// already. It runs in the caller's transaction, and fails without one.
func (s Store) InsertTask(ctx context.Context, task agents.Task) error {
	key, keyErr := s.db.ID(agentPrefix, task.AgentID)
	project, projectErr := s.db.ID(projectPrefix, task.ProjectID)
	launch, launchErr := s.db.ID(launchPrefix, task.LaunchID)

	err := errors.Join(keyErr, projectErr, launchErr)
	if err != nil {
		return fmt.Errorf("insert agent task: %w", err)
	}

	tx, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("insert agent task: %w", err)
	}

	created := s.db.TimeValue(task.CreatedAt)

	_, err = tx.ExecContext(ctx, `INSERT INTO agent_tasks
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
		none            agents.Task
		launch          string
		outcome, reason sql.NullString
		created, ended  database.Time
	)

	task := agents.Task{
		AgentID: agentID, ProjectID: projectID, LaunchID: "", State: "",
		CreatedAt: none.CreatedAt, Outcome: "", Reason: "", ExitCode: nil,
		EndedAt: none.EndedAt,
	}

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

// EndTask ends a task, in the caller's transaction, and fails without one. It returns
// true only for the call that ended the task. A later one changes nothing and returns
// false, so a caller can act on the end once.
func (s Store) EndTask(ctx context.Context, end agents.TaskEnd) (bool, error) {
	key, err := s.db.ID(agentPrefix, end.AgentID)
	if err != nil {
		return false, fmt.Errorf("end agent task: %w", err)
	}

	tx, err := s.db.Tx(ctx)
	if err != nil {
		return false, fmt.Errorf("end agent task: %w", err)
	}

	// On PostgreSQL, a second end waits for the first one's transaction, and then
	// finds no task that's still open.
	statement := `UPDATE agent_tasks SET state=$1, outcome=$2, reason=$3, exit_code=$4,
		ended_at=` + s.db.Now() + `, updated_at=` + s.db.Now() + `
		WHERE id=$5 AND state<>$1 RETURNING id`

	err = database.WriteOne(tx.QueryRowContext(ctx, statement, string(agents.TaskEnded),
		string(end.Outcome), database.Optional(end.Reason), end.ExitCode, key), sql.ErrNoRows)

	switch {
	case err == nil:
		return true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return false, fmt.Errorf("end agent task: %w", err)
	}

	// The task had ended already, or there's none.
	err = database.WriteOne(tx.QueryRowContext(ctx,
		`SELECT id FROM agent_tasks WHERE id=$1`, key), agents.ErrTaskNotFound)
	if err != nil {
		return false, fmt.Errorf("end agent task: %w", err)
	}

	return false, nil
}
