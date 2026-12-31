-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
CREATE UNIQUE INDEX workload_instances_workload_id_number_key
    ON workload_instances (workload_id, number);
-- The new index also finds the instances of a workload.
DROP INDEX workload_instances_workload_id_idx;
