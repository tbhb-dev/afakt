-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
ALTER TABLE workload_instances ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT workload_instances_workload_id_number_key UNIQUE (workload_id, number);
-- The new index also finds the instances of a workload.
DROP INDEX workload_instances_workload_id_idx;
