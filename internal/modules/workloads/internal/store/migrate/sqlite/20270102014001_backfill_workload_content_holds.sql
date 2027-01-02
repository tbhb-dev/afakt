-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
INSERT OR IGNORE INTO workload_content_holds (content_id, owner)
SELECT content_id, 'output-part:' || instance_id || ':' || stream || ':' || part_offset FROM workload_output_parts;

INSERT OR IGNORE INTO workload_content_holds (content_id, owner)
SELECT content_id, 'patch:' || instance_id FROM workload_patches;

INSERT OR IGNORE INTO workload_content_holds (content_id, owner)
SELECT stdin_workload_content_id, 'workload:' || id FROM workloads
WHERE stdin_workload_content_id IS NOT NULL AND ended_at IS NULL;

UPDATE workloads SET stdin_workload_content_id = NULL WHERE stdin_workload_content_id IS NOT NULL AND ended_at IS NOT NULL;
