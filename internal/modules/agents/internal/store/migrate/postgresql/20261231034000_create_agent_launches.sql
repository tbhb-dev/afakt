-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- One row for each agent launch. The request has the prompt. The project, the
-- workload, its instance, and the worker are other modules' records, so no ID has a
-- foreign key. The output is bytes, because a harness can write any byte.
CREATE TABLE agent_launches (
    id uuid CONSTRAINT agent_launches_pkey PRIMARY KEY,
    project_id uuid NOT NULL,
    request text NOT NULL,
    created_at timestamptz NOT NULL,
    state text NOT NULL CONSTRAINT agent_launches_state_check CHECK (state IN ('running', 'succeeded', 'failed', 'cancelled', 'timed-out', 'lost')),
    workload_id uuid,
    workload_instance_id uuid,
    worker_id uuid,
    reason text,
    exit_code integer,
    stdout bytea,
    stderr bytea,
    ended_at timestamptz,
    CONSTRAINT agent_launches_workload_check CHECK ((workload_id IS NULL) = (workload_instance_id IS NULL)),
    CONSTRAINT agent_launches_end_check CHECK ((state = 'running') = (ended_at IS NULL))
);

CREATE INDEX agent_launches_workload_id_idx ON agent_launches (workload_id);
CREATE INDEX agent_launches_running_idx ON agent_launches (project_id, id) WHERE state = 'running';
