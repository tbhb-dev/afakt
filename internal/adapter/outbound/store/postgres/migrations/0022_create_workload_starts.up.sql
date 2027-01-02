-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE workload_starts (
    id uuid CONSTRAINT workload_starts_pkey PRIMARY KEY,
    workload_id uuid NOT NULL CONSTRAINT workload_starts_workload_id_fkey REFERENCES workloads (id),
    project_id uuid NOT NULL CONSTRAINT workload_starts_project_id_fkey REFERENCES projects (id),
    request_key text NOT NULL CONSTRAINT workload_starts_request_key_check CHECK (length(request_key) BETWEEN 1 AND 255),
    request_digest text NOT NULL CONSTRAINT workload_starts_request_digest_check CHECK (request_digest ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    queued_at timestamptz NOT NULL,
    command jsonb NOT NULL CONSTRAINT workload_starts_command_check CHECK (jsonb_typeof(command) = 'array'),
    active_deadline bigint CONSTRAINT workload_starts_active_deadline_check CHECK (active_deadline > 0), -- nanoseconds
    is_exclusive boolean NOT NULL,
    exclusive_text text CONSTRAINT workload_starts_exclusive_text_check CHECK (exclusive_text IS NULL OR (is_exclusive AND length(exclusive_text) <= 1024)),
    state text NOT NULL CONSTRAINT workload_starts_state_check CHECK (state IN
        ('held', 'waiting', 'reserved', 'withdrawn', 'claimed', 'ended')),
    ended_at timestamptz,
    revision bigint NOT NULL CONSTRAINT workload_starts_revision_check CHECK (revision >= 1),
    CONSTRAINT workload_starts_state_ended_check CHECK ((state = 'ended') = (ended_at IS NOT NULL)),
    CONSTRAINT workload_starts_project_id_request_key_key UNIQUE (project_id, request_key)
);

CREATE INDEX workload_starts_workload_id_idx ON workload_starts (workload_id);
CREATE UNIQUE INDEX workload_starts_workload_id_key ON workload_starts (workload_id) WHERE ended_at IS NULL;
