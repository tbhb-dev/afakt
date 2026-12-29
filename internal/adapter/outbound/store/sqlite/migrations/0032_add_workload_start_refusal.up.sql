-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The last time that a worker didn't take a start. refusals counts the tries
-- that failed there, and retry_after is when the next one is due.
ALTER TABLE workload_starts ADD COLUMN refusals INTEGER NOT NULL DEFAULT 0
    CONSTRAINT workload_starts_refusals_check CHECK (refusals >= 0);
ALTER TABLE workload_starts ADD COLUMN retry_after TEXT;
ALTER TABLE workload_starts ADD COLUMN refusal_reason TEXT
    CONSTRAINT workload_starts_refusal_reason_check CHECK (length(refusal_reason) BETWEEN 1 AND 63 AND refusal_reason NOT GLOB '*[^a-z-]*');
ALTER TABLE workload_starts ADD COLUMN refusal_message TEXT
    CONSTRAINT workload_starts_refusal_message_check CHECK (length(refusal_message) <= 200 AND instr(refusal_message, char(0)) = 0);
ALTER TABLE workload_starts ADD COLUMN refusal_worker_name TEXT
    CONSTRAINT workload_starts_refusal_worker_name_check CHECK (length(refusal_worker_name) <= 63);
