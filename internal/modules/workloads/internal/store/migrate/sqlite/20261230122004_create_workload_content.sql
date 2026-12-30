-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- A start refers to its input. The two tables refer to each other, so the column
-- of workload_starts comes after its table.
CREATE TABLE workload_content (
    id TEXT NOT NULL CONSTRAINT workload_content_pkey PRIMARY KEY,
    project_id TEXT NOT NULL,
    object_name TEXT NOT NULL CONSTRAINT workload_content_object_name_check CHECK (length(object_name) BETWEEN 1 AND 255),
    object_nuid TEXT CONSTRAINT workload_content_object_nuid_check CHECK (length(object_nuid) BETWEEN 1 AND 64),
    kind TEXT NOT NULL CONSTRAINT workload_content_kind_check CHECK (kind IN ('input', 'output')),
    start_id TEXT CONSTRAINT workload_content_start_id_fkey REFERENCES workload_starts (id),
    stream TEXT CONSTRAINT workload_content_stream_check CHECK (stream IN ('stdout', 'stderr')),
    size INTEGER NOT NULL CONSTRAINT workload_content_size_check CHECK (size >= 0),
    digest TEXT NOT NULL CONSTRAINT workload_content_digest_check CHECK (length(digest) = 71 AND digest GLOB 'sha256:*' AND substr(digest, 8) NOT GLOB '*[^0-9a-f]*'),
    state TEXT NOT NULL CONSTRAINT workload_content_state_check CHECK (state IN ('writing', 'available', 'deleting')),
    created_at TEXT NOT NULL,
    write_until TEXT NOT NULL,
    available_at TEXT,
    deleting_at TEXT,
    CONSTRAINT workload_content_start_check CHECK ((kind = 'output') = (start_id IS NOT NULL) AND (kind = 'output') = (stream IS NOT NULL)),
    CONSTRAINT workload_content_writing_check CHECK (state <> 'writing' OR (available_at IS NULL AND object_nuid IS NULL)),
    CONSTRAINT workload_content_available_check CHECK (state <> 'available' OR (available_at IS NOT NULL AND object_nuid IS NOT NULL)),
    CONSTRAINT workload_content_deleting_check CHECK ((state = 'deleting') = (deleting_at IS NOT NULL)),
    CONSTRAINT workload_content_object_name_key UNIQUE (object_name)
);

CREATE INDEX workload_content_start_id_idx ON workload_content (start_id);
CREATE INDEX workload_content_state_idx ON workload_content (state, id);
CREATE INDEX workload_content_object_nuid_idx ON workload_content (object_nuid);

ALTER TABLE workload_starts ADD COLUMN input_content_id TEXT
    CONSTRAINT workload_starts_input_content_id_fkey REFERENCES workload_content (id);
CREATE INDEX workload_starts_input_content_id_idx ON workload_starts (input_content_id);
