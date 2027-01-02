-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE UNIQUE INDEX agent_launches_workload_instance_id_key ON agent_launches (workload_instance_id)
    WHERE workload_instance_id IS NOT NULL;
