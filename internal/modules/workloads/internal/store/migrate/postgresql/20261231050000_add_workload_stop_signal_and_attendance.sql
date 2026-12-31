-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- stop_signal is what the main process gets first at a stop of a claimed instance,
-- and is_attended says that a client waits for the instance.
ALTER TABLE workload_instances ADD COLUMN stop_signal text
    CONSTRAINT workload_instances_stop_signal_check CHECK (stop_signal IN ('INT', 'TERM', 'HUP'));
ALTER TABLE workload_instances ADD COLUMN is_attended boolean NOT NULL DEFAULT false;
