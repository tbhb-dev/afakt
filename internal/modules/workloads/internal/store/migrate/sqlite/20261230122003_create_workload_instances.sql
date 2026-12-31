-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- claim_run and claim_control_no are those of the claim. listed_no is the
-- reservation under which the worker's reports have listed the instance, and
-- had_creation_marker is NULL while nobody knows.
CREATE TABLE workload_instances (
    id TEXT NOT NULL CONSTRAINT workload_instances_pkey PRIMARY KEY,
    workload_id TEXT NOT NULL CONSTRAINT workload_instances_workload_id_fkey REFERENCES workloads (id),
    project_id TEXT NOT NULL,
    request_namespace TEXT NOT NULL CONSTRAINT workload_instances_request_namespace_check CHECK (request_namespace IN ('api', 'internal')),
    request_key TEXT NOT NULL CONSTRAINT workload_instances_request_key_check CHECK (length(request_key) BETWEEN 1 AND 255 AND instr(request_key, char(0)) = 0),
    request_digest TEXT NOT NULL CONSTRAINT workload_instances_request_digest_check CHECK (length(request_digest) = 64 AND instr(request_digest, char(0)) = 0 AND request_digest NOT GLOB '*[^0-9a-f]*'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    queued_at TEXT NOT NULL,
    command TEXT NOT NULL CONSTRAINT workload_instances_command_check CHECK (json_valid(command) AND json_type(command) = 'array'),
    active_deadline INTEGER CONSTRAINT workload_instances_active_deadline_check CHECK (active_deadline > 0), -- nanoseconds
    is_exclusive INTEGER NOT NULL CONSTRAINT workload_instances_is_exclusive_check CHECK (is_exclusive IN (0, 1)),
    exclusive_text TEXT CONSTRAINT workload_instances_exclusive_text_check CHECK (exclusive_text IS NULL OR (is_exclusive AND length(exclusive_text) <= 1024 AND instr(exclusive_text, char(0)) = 0)),
    state TEXT NOT NULL CONSTRAINT workload_instances_state_check CHECK (state IN
        ('held', 'waiting', 'reserved', 'withdrawn', 'claimed', 'ended')),
    ended_at TEXT,
    worker_id TEXT CONSTRAINT workload_instances_worker_id_fkey REFERENCES workers (id),
    reservation_no INTEGER CONSTRAINT workload_instances_reservation_no_check CHECK (reservation_no >= 1),
    reserved_at TEXT,
    claimed_at TEXT,
    started_at TEXT,
    finished_at TEXT,
    stop_requested_at TEXT,
    stop_reason TEXT CONSTRAINT workload_instances_stop_reason_check CHECK (length(stop_reason) BETWEEN 1 AND 63 AND instr(stop_reason, char(0)) = 0 AND stop_reason NOT GLOB '*[^a-z-]*' AND stop_reason NOT GLOB '-*' AND stop_reason NOT GLOB '*-' AND stop_reason NOT GLOB '*--*'),
    outcome TEXT CONSTRAINT workload_instances_outcome_check CHECK (outcome IN ('succeeded', 'failed', 'stopped', 'lost')),
    reason TEXT CONSTRAINT workload_instances_reason_check CHECK (length(reason) BETWEEN 1 AND 63 AND instr(reason, char(0)) = 0 AND reason NOT GLOB '*[^a-z-]*' AND reason NOT GLOB '-*' AND reason NOT GLOB '*-' AND reason NOT GLOB '*--*'),
    exit_code INTEGER CONSTRAINT workload_instances_exit_code_check CHECK (exit_code BETWEEN 0 AND 255),
    revision INTEGER NOT NULL CONSTRAINT workload_instances_revision_check CHECK (revision >= 1),
    is_output_missing INTEGER NOT NULL DEFAULT 0 CONSTRAINT workload_instances_is_output_missing_check CHECK (is_output_missing IN (0, 1)),
    had_creation_marker INTEGER
        CONSTRAINT workload_instances_had_creation_marker_check CHECK (had_creation_marker IN (0, 1)),
    reserve_control_no INTEGER
        CONSTRAINT workload_instances_reserve_control_no_check CHECK (reserve_control_no >= 1),
    claim_control_no INTEGER
        CONSTRAINT workload_instances_claim_control_no_check CHECK (claim_control_no >= 1),
    stop_control_no INTEGER
        CONSTRAINT workload_instances_stop_control_no_check CHECK (stop_control_no >= 1),
    termination_grace INTEGER -- nanoseconds
        CONSTRAINT workload_instances_termination_grace_check CHECK (termination_grace BETWEEN 0 AND 60000000000),
    claim_run INTEGER
        CONSTRAINT workload_instances_claim_run_check CHECK (claim_run >= 1),
    deadline_at TEXT,
    image_digest TEXT
        CONSTRAINT workload_instances_image_digest_check CHECK (length(image_digest) = 71 AND image_digest GLOB 'sha256:*' AND substr(image_digest, 8) NOT GLOB '*[^0-9a-f]*'),
    refusals INTEGER NOT NULL DEFAULT 0
        CONSTRAINT workload_instances_refusals_check CHECK (refusals >= 0),
    retry_after TEXT,
    refusal_reason TEXT
        CONSTRAINT workload_instances_refusal_reason_check CHECK (length(refusal_reason) BETWEEN 1 AND 63 AND refusal_reason NOT GLOB '*[^a-z-]*'),
    refusal_message TEXT
        CONSTRAINT workload_instances_refusal_message_check CHECK (length(refusal_message) <= 200 AND instr(refusal_message, char(0)) = 0),
    refusal_worker_name TEXT
        CONSTRAINT workload_instances_refusal_worker_name_check CHECK (length(refusal_worker_name) <= 63),
    listed_no INTEGER
        CONSTRAINT workload_instances_listed_no_check CHECK (listed_no >= 1),
    progress INTEGER
        CONSTRAINT workload_instances_progress_check CHECK (progress >= 0),
    progressed_at TEXT,
    CONSTRAINT workload_instances_reservation_check CHECK ((worker_id IS NULL) = (reservation_no IS NULL) AND (worker_id IS NULL) = (reserved_at IS NULL)),
    CONSTRAINT workload_instances_state_reservation_check CHECK (state = 'ended' OR (state IN ('reserved', 'withdrawn', 'claimed')) = (reservation_no IS NOT NULL)),
    CONSTRAINT workload_instances_state_claimed_check CHECK (state <> 'claimed' OR claimed_at IS NOT NULL),
    CONSTRAINT workload_instances_claimed_at_check CHECK (claimed_at IS NULL OR (state IN ('claimed', 'ended') AND reservation_no IS NOT NULL)),
    CONSTRAINT workload_instances_started_at_check CHECK (started_at IS NULL OR claimed_at IS NOT NULL),
    CONSTRAINT workload_instances_finished_at_check CHECK (finished_at IS NULL OR started_at IS NOT NULL),
    CONSTRAINT workload_instances_stop_check CHECK ((stop_requested_at IS NULL) = (stop_reason IS NULL)),
    CONSTRAINT workload_instances_state_outcome_check CHECK (CASE state WHEN 'ended' THEN outcome IS NOT NULL WHEN 'claimed' THEN TRUE ELSE outcome IS NULL END),
    CONSTRAINT workload_instances_outcome_reason_check CHECK (outcome IS NOT NULL OR (reason IS NULL AND exit_code IS NULL)),
    CONSTRAINT workload_instances_succeeded_check CHECK (outcome IS NOT 'succeeded' OR exit_code IS 0),
    CONSTRAINT workload_instances_state_ended_check CHECK ((state = 'ended') = (ended_at IS NOT NULL)),
    CONSTRAINT workload_instances_project_id_request_namespace_request_key_key UNIQUE (project_id, request_namespace, request_key)
);

CREATE INDEX workload_instances_workload_id_idx ON workload_instances (workload_id);
CREATE INDEX workload_instances_worker_id_idx ON workload_instances (worker_id);
CREATE UNIQUE INDEX workload_instances_workload_id_key ON workload_instances (workload_id) WHERE ended_at IS NULL;
CREATE UNIQUE INDEX workload_instances_worker_reserved_key ON workload_instances (worker_id)
    WHERE state = 'reserved';
