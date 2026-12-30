-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- How far a worker's preparation is. listed_no is the reservation under which
-- the worker's reports have listed the start, progress the largest value that
-- they have had, and progressed_at when it last grew.
ALTER TABLE workload_starts ADD COLUMN listed_no bigint
    CONSTRAINT workload_starts_listed_no_check CHECK (listed_no >= 1);
ALTER TABLE workload_starts ADD COLUMN progress bigint
    CONSTRAINT workload_starts_progress_check CHECK (progress >= 0);
ALTER TABLE workload_starts ADD COLUMN progressed_at timestamptz;
