-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Idempotency keys for agent task submissions, scoped by project and caller, with 24h retention.
CREATE TABLE agent_submit_keys (
    project_id uuid NOT NULL,
    caller text NOT NULL CONSTRAINT agent_submit_keys_caller_check CHECK (length(caller) <= 255),
    idempotency_key text NOT NULL CONSTRAINT agent_submit_keys_idempotency_key_check CHECK (length(idempotency_key) BETWEEN 1 AND 255),
    request_digest text NOT NULL CONSTRAINT agent_submit_keys_request_digest_check CHECK (request_digest ~ '^[0-9a-f]{64}$'),
    agent_task_id uuid NOT NULL CONSTRAINT agent_submit_keys_agent_task_id_fkey REFERENCES agent_tasks (id) ON DELETE CASCADE,
    agent_launch_id uuid NOT NULL CONSTRAINT agent_submit_keys_agent_launch_id_fkey REFERENCES agent_launches (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT agent_submit_keys_pkey PRIMARY KEY (project_id, caller, idempotency_key),
    CONSTRAINT agent_submit_keys_expires_check CHECK (expires_at > created_at)
);

CREATE INDEX agent_submit_keys_expires_at_idx ON agent_submit_keys (expires_at);
