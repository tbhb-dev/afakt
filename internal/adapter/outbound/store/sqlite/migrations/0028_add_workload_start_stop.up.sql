-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Each worker numbers its claims and stops in one sequence, and its report
-- repeats the last number that it has stored. A start without a number of its
-- claim is one that no report can cover.
ALTER TABLE workers ADD COLUMN control_no INTEGER NOT NULL DEFAULT 0
    CONSTRAINT workers_control_no_check CHECK (control_no >= 0);
ALTER TABLE workload_starts ADD COLUMN claim_control_no INTEGER
    CONSTRAINT workload_starts_claim_control_no_check CHECK (claim_control_no >= 1);
ALTER TABLE workload_starts ADD COLUMN stop_control_no INTEGER
    CONSTRAINT workload_starts_stop_control_no_check CHECK (stop_control_no >= 1);
ALTER TABLE workload_starts ADD COLUMN termination_grace INTEGER -- nanoseconds
    CONSTRAINT workload_starts_termination_grace_check CHECK (termination_grace BETWEEN 0 AND 60000000000);
