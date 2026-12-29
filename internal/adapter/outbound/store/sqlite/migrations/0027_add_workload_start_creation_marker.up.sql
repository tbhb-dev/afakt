-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Whether a marker for the creation of the virtual machine existed at the end.
-- NULL means that nobody knows, as for a start that the server lost.
ALTER TABLE workload_starts ADD COLUMN had_creation_marker INTEGER
    CONSTRAINT workload_starts_had_creation_marker_check CHECK (had_creation_marker IN (0, 1));
