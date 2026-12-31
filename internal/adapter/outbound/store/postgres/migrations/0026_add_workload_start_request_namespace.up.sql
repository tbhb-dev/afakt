-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- No server has a start yet, so the new column needs no default.
ALTER TABLE workload_starts
    ADD COLUMN request_namespace text NOT NULL CONSTRAINT workload_starts_request_namespace_check CHECK (request_namespace IN ('api', 'internal')),
    DROP CONSTRAINT workload_starts_project_id_request_key_key,
    ADD CONSTRAINT workload_starts_project_id_request_namespace_request_key_key UNIQUE (project_id, request_namespace, request_key);
