-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- One row for each agent task, under the ID of its agent. The task has a state of its
-- own, and it's over only once that's 'ended'. The project is another module's record,
-- so it has no foreign key. outcome and ended_at are NULL until the task ends, reason
-- when there's nothing to say, and exit_code when nobody knows it.
CREATE TABLE agent_tasks (
    id uuid CONSTRAINT agent_tasks_pkey PRIMARY KEY,
    project_id uuid NOT NULL,
    newest_agent_launch_id uuid NOT NULL
        CONSTRAINT agent_tasks_newest_agent_launch_id_key UNIQUE
        CONSTRAINT agent_tasks_newest_agent_launch_id_fkey REFERENCES agent_launches (id),
    state text NOT NULL CONSTRAINT agent_tasks_state_check CHECK (state IN ('queued', 'running', 'stopping', 'ended')),
    outcome text CONSTRAINT agent_tasks_outcome_check CHECK (outcome IN ('succeeded', 'failed', 'cancelled', 'timed-out', 'lost', 'refused')),
    reason text,
    exit_code integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    CONSTRAINT agent_tasks_end_check CHECK (
        (state = 'ended') = (outcome IS NOT NULL)
        AND (state = 'ended') = (ended_at IS NOT NULL)
        AND (state = 'ended' OR exit_code IS NULL))
);
