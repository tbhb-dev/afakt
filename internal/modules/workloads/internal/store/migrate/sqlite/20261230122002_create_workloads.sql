-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- reason says why the server ended a workload without a plan.
CREATE TABLE workloads (
    id TEXT NOT NULL CONSTRAINT workloads_pkey PRIMARY KEY,
    project_id TEXT NOT NULL,
    name TEXT CONSTRAINT workloads_name_check CHECK (length(name) <= 63 AND instr(name, char(0)) = 0 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    spec TEXT NOT NULL CONSTRAINT workloads_spec_check CHECK (json_valid(spec) AND json_type(spec) = 'object'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    first_claimed_at TEXT,
    ttl INTEGER NOT NULL CONSTRAINT workloads_ttl_check CHECK (ttl > 0), -- nanoseconds
    last_reservation INTEGER NOT NULL DEFAULT 0 CONSTRAINT workloads_last_reservation_check CHECK (last_reservation >= 0),
    worker_id TEXT CONSTRAINT workloads_worker_id_fkey REFERENCES workers (id),
    state TEXT NOT NULL CONSTRAINT workloads_state_check CHECK (state IN
        ('waiting', 'provisioning', 'created', 'running', 'exited', 'terminating', 'terminated', 'quarantined', 'lost')),
    termination_requested_at TEXT,
    terminated_at TEXT,
    ended_at TEXT,
    revision INTEGER NOT NULL CONSTRAINT workloads_revision_check CHECK (revision >= 1),
    reason TEXT
        CONSTRAINT workloads_reason_check CHECK (length(reason) BETWEEN 1 AND 63 AND reason NOT GLOB '*[^a-z-]*'),
    CONSTRAINT workloads_state_ended_check CHECK ((state IN ('terminated', 'lost')) = (ended_at IS NOT NULL))
);

CREATE INDEX workloads_project_id_idx ON workloads (project_id);
CREATE INDEX workloads_worker_id_idx ON workloads (worker_id);
CREATE UNIQUE INDEX workloads_project_id_name_key ON workloads (project_id, name)
    WHERE name IS NOT NULL AND ended_at IS NULL;
