-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- stop_signal is what the main process gets first at a stop of a claimed start,
-- and is_attended says that a client waits for the instance.
ALTER TABLE workload_starts ADD COLUMN stop_signal TEXT
    CONSTRAINT workload_starts_stop_signal_check CHECK (stop_signal IN ('INT', 'TERM', 'HUP'));
ALTER TABLE workload_starts ADD COLUMN is_attended INTEGER NOT NULL DEFAULT 0
    CONSTRAINT workload_starts_is_attended_check CHECK (is_attended IN (0, 1));
