-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- reason says why the server ended a workload without a plan.
CREATE TABLE workloads (
    id uuid CONSTRAINT workloads_pkey PRIMARY KEY,
    project_id uuid NOT NULL,
    name text CONSTRAINT workloads_name_check CHECK (name ~ '^[a-z][a-z0-9-]{0,62}$'),
    spec jsonb NOT NULL CONSTRAINT workloads_spec_check CHECK (jsonb_typeof(spec) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    first_claimed_at timestamptz,
    ttl bigint NOT NULL CONSTRAINT workloads_ttl_check CHECK (ttl > 0), -- nanoseconds
    last_reservation bigint NOT NULL DEFAULT 0 CONSTRAINT workloads_last_reservation_check CHECK (last_reservation >= 0),
    worker_id uuid CONSTRAINT workloads_worker_id_fkey REFERENCES workers (id),
    state text NOT NULL CONSTRAINT workloads_state_check CHECK (state IN
        ('waiting', 'provisioning', 'created', 'running', 'exited', 'terminating', 'terminated', 'quarantined', 'lost')),
    termination_requested_at timestamptz,
    terminated_at timestamptz,
    ended_at timestamptz,
    revision bigint NOT NULL CONSTRAINT workloads_revision_check CHECK (revision >= 1),
    reason text
        CONSTRAINT workloads_reason_check CHECK (reason ~ '^[a-z-]{1,63}$'),
    CONSTRAINT workloads_state_ended_check CHECK ((state IN ('terminated', 'lost')) = (ended_at IS NOT NULL))
);

CREATE INDEX workloads_project_id_idx ON workloads (project_id);
CREATE INDEX workloads_worker_id_idx ON workloads (worker_id);
CREATE UNIQUE INDEX workloads_project_id_name_key ON workloads (project_id, name)
    WHERE name IS NOT NULL AND ended_at IS NULL;
