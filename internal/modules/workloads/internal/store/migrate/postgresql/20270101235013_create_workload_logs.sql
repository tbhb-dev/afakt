-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- The instance identifies the workload. Bytes is also the position of the End,
-- when there is one. The log row and its totals outlive removal of its objects.
CREATE TABLE workload_logs (
    instance_id uuid NOT NULL CONSTRAINT workload_logs_instance_id_fkey REFERENCES workload_instances (id),
    container text NOT NULL CONSTRAINT workload_logs_container_check CHECK (container <> ''),
    run bigint NOT NULL CONSTRAINT workload_logs_run_check CHECK (run >= 1),
    keep text NOT NULL CONSTRAINT workload_logs_keep_check CHECK (keep IN ('Newest', 'Whole')),
    state text NOT NULL DEFAULT 'Open' CONSTRAINT workload_logs_state_check CHECK (state IN ('Open', 'Complete', 'Incomplete')),
    bytes bigint NOT NULL DEFAULT 0 CONSTRAINT workload_logs_bytes_check CHECK (bytes >= 0),
    stored_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT workload_logs_stored_bytes_check CHECK (stored_bytes >= 0),
    gaps jsonb NOT NULL DEFAULT '[]' CONSTRAINT workload_logs_gaps_check CHECK (jsonb_typeof(gaps) = 'array'),
    end_reason text CONSTRAINT workload_logs_end_reason_check CHECK (end_reason IN ('NotStarted', 'Exited', 'GuestLost', 'SupervisorLost', 'WorkerLost')),
    is_left_running boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workload_logs_end_check CHECK ((state = 'Open') = (end_reason IS NULL)
        AND (end_reason IS NOT NULL OR NOT is_left_running)
        AND (end_reason <> 'NotStarted' OR (state = 'Complete' AND bytes = 0 AND NOT is_left_running))
        AND (state <> 'Complete' OR end_reason IN ('NotStarted', 'Exited'))),
    CONSTRAINT workload_logs_pkey PRIMARY KEY (instance_id, container, run)
);

-- Positions include gaps. Output bytes exclude gaps, and stored bytes count
-- the encoded object. Deletion can hide a row while retaining its object name.
CREATE TABLE workload_log_segments (
    instance_id uuid NOT NULL,
    container text NOT NULL,
    run bigint NOT NULL,
    first_position bigint NOT NULL CONSTRAINT workload_log_segments_first_position_check CHECK (first_position >= 0),
    next_position bigint NOT NULL CONSTRAINT workload_log_segments_next_position_check CHECK (next_position > first_position),
    output_bytes bigint NOT NULL CONSTRAINT workload_log_segments_output_bytes_check
        CHECK (output_bytes BETWEEN 0 AND 1048576 AND output_bytes <= next_position - first_position),
    stored_bytes bigint NOT NULL CONSTRAINT workload_log_segments_stored_bytes_check CHECK (stored_bytes > 0),
    object_name text NOT NULL CONSTRAINT workload_log_segments_object_name_check CHECK (object_name <> ''),
    digest text NOT NULL CONSTRAINT workload_log_segments_digest_check CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    is_deleting boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workload_log_segments_log_fkey FOREIGN KEY (instance_id, container, run) REFERENCES workload_logs (instance_id, container, run),
    CONSTRAINT workload_log_segments_object_name_key UNIQUE (object_name),
    CONSTRAINT workload_log_segments_pkey PRIMARY KEY (instance_id, container, run, first_position)
);
