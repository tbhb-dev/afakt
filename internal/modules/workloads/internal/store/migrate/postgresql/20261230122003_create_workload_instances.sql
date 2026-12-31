-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- claim_run and claim_control_no are those of the claim. listed_no is the
-- reservation under which the worker's reports have listed the instance, and
-- had_creation_marker is NULL while nobody knows.
CREATE TABLE workload_instances (
    id uuid CONSTRAINT workload_instances_pkey PRIMARY KEY,
    workload_id uuid NOT NULL CONSTRAINT workload_instances_workload_id_fkey REFERENCES workloads (id),
    project_id uuid NOT NULL,
    request_key text NOT NULL CONSTRAINT workload_instances_request_key_check CHECK (length(request_key) BETWEEN 1 AND 255),
    request_digest text NOT NULL CONSTRAINT workload_instances_request_digest_check CHECK (request_digest ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    queued_at timestamptz NOT NULL,
    command jsonb NOT NULL CONSTRAINT workload_instances_command_check CHECK (jsonb_typeof(command) = 'array'),
    active_deadline bigint CONSTRAINT workload_instances_active_deadline_check CHECK (active_deadline > 0), -- nanoseconds
    is_exclusive boolean NOT NULL,
    exclusive_text text CONSTRAINT workload_instances_exclusive_text_check CHECK (exclusive_text IS NULL OR (is_exclusive AND length(exclusive_text) <= 1024)),
    state text NOT NULL CONSTRAINT workload_instances_state_check CHECK (state IN
        ('held', 'waiting', 'reserved', 'withdrawn', 'claimed', 'ended')),
    ended_at timestamptz,
    revision bigint NOT NULL CONSTRAINT workload_instances_revision_check CHECK (revision >= 1),
    request_namespace text NOT NULL CONSTRAINT workload_instances_request_namespace_check CHECK (request_namespace IN ('api', 'internal')),
    worker_id uuid CONSTRAINT workload_instances_worker_id_fkey REFERENCES workers (id),
    reservation_no bigint CONSTRAINT workload_instances_reservation_no_check CHECK (reservation_no >= 1),
    reserved_at timestamptz,
    claimed_at timestamptz,
    started_at timestamptz,
    finished_at timestamptz,
    stop_requested_at timestamptz,
    stop_reason text CONSTRAINT workload_instances_stop_reason_check CHECK (stop_reason ~ '^[a-z]+(-[a-z]+)*$' AND length(stop_reason) <= 63),
    outcome text CONSTRAINT workload_instances_outcome_check CHECK (outcome IN ('succeeded', 'failed', 'stopped', 'lost')),
    reason text CONSTRAINT workload_instances_reason_check CHECK (reason ~ '^[a-z]+(-[a-z]+)*$' AND length(reason) <= 63),
    exit_code integer CONSTRAINT workload_instances_exit_code_check CHECK (exit_code BETWEEN 0 AND 255),
    is_output_missing boolean NOT NULL DEFAULT false,
    had_creation_marker boolean,
    reserve_control_no bigint
        CONSTRAINT workload_instances_reserve_control_no_check CHECK (reserve_control_no >= 1),
    claim_control_no bigint CONSTRAINT workload_instances_claim_control_no_check CHECK (claim_control_no >= 1),
    stop_control_no bigint CONSTRAINT workload_instances_stop_control_no_check CHECK (stop_control_no >= 1),
    termination_grace bigint CONSTRAINT workload_instances_termination_grace_check CHECK (termination_grace BETWEEN 0 AND 60000000000), -- nanoseconds
    claim_run bigint
        CONSTRAINT workload_instances_claim_run_check CHECK (claim_run >= 1),
    deadline_at timestamptz,
    image_digest text
        CONSTRAINT workload_instances_image_digest_check CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    refusals bigint NOT NULL DEFAULT 0
        CONSTRAINT workload_instances_refusals_check CHECK (refusals >= 0),
    retry_after timestamptz,
    refusal_reason text
        CONSTRAINT workload_instances_refusal_reason_check CHECK (refusal_reason ~ '^[a-z-]{1,63}$'),
    refusal_message text
        CONSTRAINT workload_instances_refusal_message_check CHECK (length(refusal_message) <= 200),
    refusal_worker_name text
        CONSTRAINT workload_instances_refusal_worker_name_check CHECK (length(refusal_worker_name) <= 63),
    listed_no bigint
        CONSTRAINT workload_instances_listed_no_check CHECK (listed_no >= 1),
    progress bigint
        CONSTRAINT workload_instances_progress_check CHECK (progress >= 0),
    progressed_at timestamptz,
    CONSTRAINT workload_instances_state_ended_check CHECK ((state = 'ended') = (ended_at IS NOT NULL)),
    CONSTRAINT workload_instances_reservation_check CHECK ((worker_id IS NULL) = (reservation_no IS NULL) AND (worker_id IS NULL) = (reserved_at IS NULL)),
    CONSTRAINT workload_instances_state_reservation_check CHECK (state = 'ended' OR (state IN ('reserved', 'withdrawn', 'claimed')) = (reservation_no IS NOT NULL)),
    CONSTRAINT workload_instances_state_claimed_check CHECK (state <> 'claimed' OR claimed_at IS NOT NULL),
    CONSTRAINT workload_instances_claimed_at_check CHECK (claimed_at IS NULL OR (state IN ('claimed', 'ended') AND reservation_no IS NOT NULL)),
    CONSTRAINT workload_instances_started_at_check CHECK (started_at IS NULL OR claimed_at IS NOT NULL),
    CONSTRAINT workload_instances_finished_at_check CHECK (finished_at IS NULL OR started_at IS NOT NULL),
    CONSTRAINT workload_instances_stop_check CHECK ((stop_requested_at IS NULL) = (stop_reason IS NULL)),
    CONSTRAINT workload_instances_state_outcome_check CHECK (CASE state WHEN 'ended' THEN outcome IS NOT NULL WHEN 'claimed' THEN TRUE ELSE outcome IS NULL END),
    CONSTRAINT workload_instances_outcome_reason_check CHECK (outcome IS NOT NULL OR (reason IS NULL AND exit_code IS NULL)),
    CONSTRAINT workload_instances_succeeded_check CHECK (outcome IS DISTINCT FROM 'succeeded' OR exit_code IS NOT DISTINCT FROM 0),
    CONSTRAINT workload_instances_project_id_request_namespace_request_key_key UNIQUE (project_id, request_namespace, request_key)
);

CREATE INDEX workload_instances_workload_id_idx ON workload_instances (workload_id);
CREATE UNIQUE INDEX workload_instances_workload_id_key ON workload_instances (workload_id) WHERE ended_at IS NULL;
CREATE INDEX workload_instances_worker_id_idx ON workload_instances (worker_id);
CREATE UNIQUE INDEX workload_instances_worker_reserved_key ON workload_instances (worker_id)
    WHERE state = 'reserved';
