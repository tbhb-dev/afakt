-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE workload_starts
    ADD COLUMN worker_id uuid CONSTRAINT workload_starts_worker_id_fkey REFERENCES workers (id),
    ADD COLUMN reservation_no bigint CONSTRAINT workload_starts_reservation_no_check CHECK (reservation_no >= 1),
    ADD COLUMN reserved_at timestamptz,
    ADD COLUMN claimed_at timestamptz,
    ADD COLUMN started_at timestamptz,
    ADD COLUMN finished_at timestamptz,
    ADD COLUMN stop_requested_at timestamptz,
    ADD COLUMN stop_reason text CONSTRAINT workload_starts_stop_reason_check CHECK (stop_reason ~ '^[a-z]+(-[a-z]+)*$' AND length(stop_reason) <= 63),
    ADD COLUMN outcome text CONSTRAINT workload_starts_outcome_check CHECK (outcome IN ('succeeded', 'failed', 'stopped', 'lost')),
    ADD COLUMN reason text CONSTRAINT workload_starts_reason_check CHECK (reason ~ '^[a-z]+(-[a-z]+)*$' AND length(reason) <= 63),
    ADD COLUMN exit_code integer CONSTRAINT workload_starts_exit_code_check CHECK (exit_code BETWEEN 0 AND 255),
    ADD CONSTRAINT workload_starts_reservation_check CHECK ((worker_id IS NULL) = (reservation_no IS NULL) AND (worker_id IS NULL) = (reserved_at IS NULL)),
    ADD CONSTRAINT workload_starts_state_reservation_check CHECK (state = 'ended' OR (state IN ('reserved', 'withdrawn', 'claimed')) = (reservation_no IS NOT NULL)),
    ADD CONSTRAINT workload_starts_state_claimed_check CHECK (state <> 'claimed' OR claimed_at IS NOT NULL),
    ADD CONSTRAINT workload_starts_claimed_at_check CHECK (claimed_at IS NULL OR (state IN ('claimed', 'ended') AND reservation_no IS NOT NULL)),
    ADD CONSTRAINT workload_starts_started_at_check CHECK (started_at IS NULL OR claimed_at IS NOT NULL),
    ADD CONSTRAINT workload_starts_finished_at_check CHECK (finished_at IS NULL OR started_at IS NOT NULL),
    ADD CONSTRAINT workload_starts_stop_check CHECK ((stop_requested_at IS NULL) = (stop_reason IS NULL)),
    ADD CONSTRAINT workload_starts_state_outcome_check CHECK (CASE state WHEN 'ended' THEN outcome IS NOT NULL WHEN 'claimed' THEN TRUE ELSE outcome IS NULL END),
    ADD CONSTRAINT workload_starts_outcome_reason_check CHECK (outcome IS NOT NULL OR (reason IS NULL AND exit_code IS NULL)),
    ADD CONSTRAINT workload_starts_succeeded_check CHECK (outcome IS DISTINCT FROM 'succeeded' OR exit_code IS NOT DISTINCT FROM 0);

CREATE INDEX workload_starts_worker_id_idx ON workload_starts (worker_id);
