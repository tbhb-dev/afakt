-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Idempotency keys for agent task submissions, scoped by project and caller, with 24h retention.
CREATE TABLE agent_submit_keys (
    project_id TEXT NOT NULL,
    caller TEXT NOT NULL CONSTRAINT agent_submit_keys_caller_check CHECK (length(caller) <= 255 AND instr(caller, char(0)) = 0),
    idempotency_key TEXT NOT NULL CONSTRAINT agent_submit_keys_idempotency_key_check CHECK (length(idempotency_key) BETWEEN 1 AND 255 AND instr(idempotency_key, char(0)) = 0),
    request_digest TEXT NOT NULL CONSTRAINT agent_submit_keys_request_digest_check CHECK (length(request_digest) = 64 AND instr(request_digest, char(0)) = 0 AND request_digest NOT GLOB '*[^0-9a-f]*'),
    agent_task_id TEXT NOT NULL CONSTRAINT agent_submit_keys_agent_task_id_fkey REFERENCES agent_tasks (id) ON DELETE CASCADE,
    agent_launch_id TEXT NOT NULL CONSTRAINT agent_submit_keys_agent_launch_id_fkey REFERENCES agent_launches (id),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    expires_at TEXT NOT NULL,
    CONSTRAINT agent_submit_keys_pkey PRIMARY KEY (project_id, caller, idempotency_key),
    CONSTRAINT agent_submit_keys_expires_check CHECK (expires_at > created_at)
) STRICT;

CREATE INDEX agent_submit_keys_expires_at_idx ON agent_submit_keys (expires_at);
