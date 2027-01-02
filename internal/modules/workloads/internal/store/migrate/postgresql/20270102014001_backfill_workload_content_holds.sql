-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
INSERT INTO workload_content_holds (content_id, owner)
SELECT content_id, 'output-part:' || instance_id::text || ':' || stream || ':' || part_offset::text FROM workload_output_parts
ON CONFLICT (content_id, owner) DO NOTHING;

INSERT INTO workload_content_holds (content_id, owner)
SELECT content_id, 'patch:' || instance_id::text FROM workload_patches
ON CONFLICT (content_id, owner) DO NOTHING;

INSERT INTO workload_content_holds (content_id, owner)
SELECT stdin_workload_content_id, 'workload:' || id::text FROM workloads
WHERE stdin_workload_content_id IS NOT NULL AND ended_at IS NULL
ON CONFLICT (content_id, owner) DO NOTHING;

UPDATE workloads SET stdin_workload_content_id = NULL WHERE stdin_workload_content_id IS NOT NULL AND ended_at IS NOT NULL;
