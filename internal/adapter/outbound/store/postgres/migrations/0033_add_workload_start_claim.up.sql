-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- What the receipt of a claim says, besides claimed_at and claim_control_no. The
-- run is the one of the worker's program that claimed. The deadline counts from
-- the claim, and never moves.
ALTER TABLE workload_starts ADD COLUMN claim_run bigint
    CONSTRAINT workload_starts_claim_run_check CHECK (claim_run >= 1);
ALTER TABLE workload_starts ADD COLUMN deadline_at timestamptz;
