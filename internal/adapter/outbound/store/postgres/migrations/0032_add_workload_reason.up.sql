-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Why the server ended a workload without a plan, such as unconfirmed.
ALTER TABLE workloads ADD COLUMN reason text
    CONSTRAINT workloads_reason_check CHECK (reason ~ '^[a-z-]{1,63}$');
