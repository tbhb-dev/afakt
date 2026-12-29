-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE workload_outputs (
    start_id uuid NOT NULL CONSTRAINT workload_outputs_start_id_fkey REFERENCES workload_starts (id),
    stream text NOT NULL CONSTRAINT workload_outputs_stream_check CHECK (stream IN ('stdout', 'stderr')),
    complete_size bigint NOT NULL CONSTRAINT workload_outputs_complete_size_check CHECK (complete_size >= 0),
    expected_size bigint CONSTRAINT workload_outputs_expected_size_check CHECK (expected_size >= 0),
    is_missing boolean NOT NULL,
    sealed_at timestamptz,
    CONSTRAINT workload_outputs_sealed_check CHECK (sealed_at IS NULL OR expected_size IS NOT NULL OR is_missing),
    CONSTRAINT workload_outputs_pkey PRIMARY KEY (start_id, stream)
);

CREATE TABLE workload_output_parts (
    start_id uuid NOT NULL,
    stream text NOT NULL,
    part_offset bigint NOT NULL CONSTRAINT workload_output_parts_part_offset_check CHECK (part_offset >= 0),
    size bigint NOT NULL CONSTRAINT workload_output_parts_size_check CHECK (size >= 1),
    digest text NOT NULL CONSTRAINT workload_output_parts_digest_check CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    content_id uuid NOT NULL CONSTRAINT workload_output_parts_content_id_fkey REFERENCES workload_content (id),
    CONSTRAINT workload_output_parts_start_id_fkey FOREIGN KEY (start_id, stream) REFERENCES workload_outputs (start_id, stream),
    CONSTRAINT workload_output_parts_content_id_key UNIQUE (content_id),
    CONSTRAINT workload_output_parts_pkey PRIMARY KEY (start_id, stream, part_offset)
);

ALTER TABLE workload_starts ADD COLUMN is_output_missing boolean NOT NULL DEFAULT false;
