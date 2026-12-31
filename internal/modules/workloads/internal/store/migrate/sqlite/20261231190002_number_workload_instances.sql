-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- The instances that are there get their numbers in the order of their creation.
UPDATE workload_instances SET number = ordered.number FROM (
    SELECT id, row_number() OVER (PARTITION BY workload_id ORDER BY created_at, id) AS number
    FROM workload_instances
) AS ordered
WHERE workload_instances.id = ordered.id;
