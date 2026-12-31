-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Why the server ended a workload without a plan, such as unconfirmed.
ALTER TABLE workloads ADD COLUMN reason TEXT
    CONSTRAINT workloads_reason_check CHECK (length(reason) BETWEEN 1 AND 63 AND reason NOT GLOB '*[^a-z-]*');
