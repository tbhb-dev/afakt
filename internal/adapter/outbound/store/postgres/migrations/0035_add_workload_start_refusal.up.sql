-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The last time that a worker didn't take a start. refusals counts the tries
-- that failed there, and retry_after is when the next one is due.
ALTER TABLE workload_starts ADD COLUMN refusals bigint NOT NULL DEFAULT 0
    CONSTRAINT workload_starts_refusals_check CHECK (refusals >= 0);
ALTER TABLE workload_starts ADD COLUMN retry_after timestamptz;
ALTER TABLE workload_starts ADD COLUMN refusal_reason text
    CONSTRAINT workload_starts_refusal_reason_check CHECK (refusal_reason ~ '^[a-z-]{1,63}$');
ALTER TABLE workload_starts ADD COLUMN refusal_message text
    CONSTRAINT workload_starts_refusal_message_check CHECK (length(refusal_message) <= 200);
ALTER TABLE workload_starts ADD COLUMN refusal_worker_name text
    CONSTRAINT workload_starts_refusal_worker_name_check CHECK (length(refusal_worker_name) <= 63);
