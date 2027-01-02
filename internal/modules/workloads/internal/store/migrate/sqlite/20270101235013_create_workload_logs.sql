-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- The instance identifies the workload. Bytes is also the position of the End,
-- when there is one. The log row and its totals outlive removal of its objects.
CREATE TABLE workload_logs (
    instance_id TEXT NOT NULL CONSTRAINT workload_logs_instance_id_fkey REFERENCES workload_instances (id),
    container TEXT NOT NULL CONSTRAINT workload_logs_container_check CHECK (container <> ''),
    run INTEGER NOT NULL CONSTRAINT workload_logs_run_check CHECK (run >= 1),
    keep TEXT NOT NULL CONSTRAINT workload_logs_keep_check CHECK (keep IN ('Newest', 'Whole')),
    state TEXT NOT NULL DEFAULT 'Open' CONSTRAINT workload_logs_state_check CHECK (state IN ('Open', 'Complete', 'Incomplete')),
    bytes INTEGER NOT NULL DEFAULT 0 CONSTRAINT workload_logs_bytes_check CHECK (bytes >= 0),
    stored_bytes INTEGER NOT NULL DEFAULT 0 CONSTRAINT workload_logs_stored_bytes_check CHECK (stored_bytes >= 0),
    gaps TEXT NOT NULL DEFAULT '[]' CONSTRAINT workload_logs_gaps_check CHECK (json_type(gaps) = 'array'),
    end_reason TEXT CONSTRAINT workload_logs_end_reason_check CHECK (end_reason IN ('NotStarted', 'Exited', 'GuestLost', 'SupervisorLost', 'WorkerLost')),
    is_left_running INTEGER NOT NULL DEFAULT false
        CONSTRAINT workload_logs_is_left_running_check CHECK (is_left_running IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    CONSTRAINT workload_logs_end_check CHECK ((state = 'Open') = (end_reason IS NULL)
        AND (end_reason IS NOT NULL OR NOT is_left_running)
        AND (end_reason <> 'NotStarted' OR (state = 'Complete' AND bytes = 0 AND NOT is_left_running))
        AND (state <> 'Complete' OR end_reason IN ('NotStarted', 'Exited'))),
    CONSTRAINT workload_logs_pkey PRIMARY KEY (instance_id, container, run)
) STRICT;

-- Positions include gaps. Output bytes exclude gaps, and stored bytes count
-- the encoded object. Deletion can hide a row while retaining its object name.
CREATE TABLE workload_log_segments (
    instance_id TEXT NOT NULL,
    container TEXT NOT NULL,
    run INTEGER NOT NULL,
    first_position INTEGER NOT NULL CONSTRAINT workload_log_segments_first_position_check CHECK (first_position >= 0),
    next_position INTEGER NOT NULL CONSTRAINT workload_log_segments_next_position_check CHECK (next_position > first_position),
    output_bytes INTEGER NOT NULL CONSTRAINT workload_log_segments_output_bytes_check
        CHECK (output_bytes BETWEEN 0 AND 1048576 AND output_bytes <= next_position - first_position),
    stored_bytes INTEGER NOT NULL CONSTRAINT workload_log_segments_stored_bytes_check CHECK (stored_bytes > 0),
    object_name TEXT NOT NULL CONSTRAINT workload_log_segments_object_name_check CHECK (object_name <> ''),
    digest TEXT NOT NULL CONSTRAINT workload_log_segments_digest_check CHECK (length(digest) = 71 AND digest GLOB 'sha256:*' AND substr(digest, 8) NOT GLOB '*[^0-9a-f]*'),
    is_deleting INTEGER NOT NULL DEFAULT false
        CONSTRAINT workload_log_segments_is_deleting_check CHECK (is_deleting IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    CONSTRAINT workload_log_segments_log_fkey FOREIGN KEY (instance_id, container, run) REFERENCES workload_logs (instance_id, container, run),
    CONSTRAINT workload_log_segments_object_name_key UNIQUE (object_name),
    CONSTRAINT workload_log_segments_pkey PRIMARY KEY (instance_id, container, run, first_position)
) STRICT;
