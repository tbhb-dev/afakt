-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- A start refers to its input. The two tables refer to each other, so the column
-- of workload_starts comes after its table.
CREATE TABLE workload_content (
    id uuid CONSTRAINT workload_content_pkey PRIMARY KEY,
    project_id uuid NOT NULL,
    object_name text NOT NULL CONSTRAINT workload_content_object_name_check CHECK (length(object_name) BETWEEN 1 AND 255),
    object_nuid text CONSTRAINT workload_content_object_nuid_check CHECK (length(object_nuid) BETWEEN 1 AND 64),
    kind text NOT NULL CONSTRAINT workload_content_kind_check CHECK (kind IN ('input', 'output')),
    start_id uuid CONSTRAINT workload_content_start_id_fkey REFERENCES workload_starts (id),
    stream text CONSTRAINT workload_content_stream_check CHECK (stream IN ('stdout', 'stderr')),
    size bigint NOT NULL CONSTRAINT workload_content_size_check CHECK (size >= 0),
    digest text NOT NULL CONSTRAINT workload_content_digest_check CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    state text NOT NULL CONSTRAINT workload_content_state_check CHECK (state IN ('writing', 'available', 'deleting')),
    created_at timestamptz NOT NULL,
    write_until timestamptz NOT NULL,
    available_at timestamptz,
    deleting_at timestamptz,
    CONSTRAINT workload_content_start_check CHECK ((kind = 'output') = (start_id IS NOT NULL) AND (kind = 'output') = (stream IS NOT NULL)),
    CONSTRAINT workload_content_writing_check CHECK (state <> 'writing' OR (available_at IS NULL AND object_nuid IS NULL)),
    CONSTRAINT workload_content_available_check CHECK (state <> 'available' OR (available_at IS NOT NULL AND object_nuid IS NOT NULL)),
    CONSTRAINT workload_content_deleting_check CHECK ((state = 'deleting') = (deleting_at IS NOT NULL)),
    CONSTRAINT workload_content_object_name_key UNIQUE (object_name)
);

CREATE INDEX workload_content_start_id_idx ON workload_content (start_id);
CREATE INDEX workload_content_state_idx ON workload_content (state, id);
CREATE INDEX workload_content_object_nuid_idx ON workload_content (object_nuid);

ALTER TABLE workload_starts ADD COLUMN input_content_id uuid
    CONSTRAINT workload_starts_input_content_id_fkey REFERENCES workload_content (id);
CREATE INDEX workload_starts_input_content_id_idx ON workload_starts (input_content_id);
