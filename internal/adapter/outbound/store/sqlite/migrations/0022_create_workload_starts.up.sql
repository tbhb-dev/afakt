-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE workload_starts (
    id TEXT NOT NULL CONSTRAINT workload_starts_pkey PRIMARY KEY,
    workload_id TEXT NOT NULL CONSTRAINT workload_starts_workload_id_fkey REFERENCES workloads (id),
    project_id TEXT NOT NULL CONSTRAINT workload_starts_project_id_fkey REFERENCES projects (id),
    request_key TEXT NOT NULL CONSTRAINT workload_starts_request_key_check CHECK (length(request_key) BETWEEN 1 AND 255 AND instr(request_key, char(0)) = 0),
    request_digest TEXT NOT NULL CONSTRAINT workload_starts_request_digest_check CHECK (length(request_digest) = 64 AND instr(request_digest, char(0)) = 0 AND request_digest NOT GLOB '*[^0-9a-f]*'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    queued_at TEXT NOT NULL,
    command TEXT NOT NULL CONSTRAINT workload_starts_command_check CHECK (json_valid(command) AND json_type(command) = 'array'),
    active_deadline INTEGER CONSTRAINT workload_starts_active_deadline_check CHECK (active_deadline > 0), -- nanoseconds
    is_exclusive INTEGER NOT NULL CONSTRAINT workload_starts_is_exclusive_check CHECK (is_exclusive IN (0, 1)),
    exclusive_text TEXT CONSTRAINT workload_starts_exclusive_text_check CHECK (exclusive_text IS NULL OR (is_exclusive AND length(exclusive_text) <= 1024 AND instr(exclusive_text, char(0)) = 0)),
    state TEXT NOT NULL CONSTRAINT workload_starts_state_check CHECK (state IN
        ('held', 'waiting', 'reserved', 'withdrawn', 'claimed', 'ended')),
    ended_at TEXT,
    revision INTEGER NOT NULL CONSTRAINT workload_starts_revision_check CHECK (revision >= 1),
    CONSTRAINT workload_starts_state_ended_check CHECK ((state = 'ended') = (ended_at IS NOT NULL)),
    CONSTRAINT workload_starts_project_id_request_key_key UNIQUE (project_id, request_key)
);

CREATE INDEX workload_starts_workload_id_idx ON workload_starts (workload_id);
CREATE UNIQUE INDEX workload_starts_workload_id_key ON workload_starts (workload_id) WHERE ended_at IS NULL;
