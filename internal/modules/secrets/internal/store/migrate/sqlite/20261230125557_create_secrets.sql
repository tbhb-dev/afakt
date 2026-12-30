-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The project belongs to another module, so no foreign key points to it.
CREATE TABLE secrets (
    id TEXT NOT NULL CONSTRAINT secrets_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1,
    project_id TEXT NOT NULL,
    name TEXT NOT NULL CONSTRAINT secrets_name_check CHECK (length(name) <= 63 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    type TEXT NOT NULL CONSTRAINT secrets_type_check CHECK (type IN (
        'claude-code-oauth-token', 'codex-login', 'agy-login', 'anthropic-api-key',
        'openai-api-key', 'gemini-api-key', 'github-packages-token', 'ssh-key', 'github-app',
        'github-token')),
    state TEXT NOT NULL CONSTRAINT secrets_state_check CHECK (state IN ('ready', 'unchecked', 'needs-rotation', 'missing', 'deleted')),
    state_reason TEXT,
    version INTEGER NOT NULL CONSTRAINT secrets_version_check CHECK (version >= 1),
    expires_at TEXT,
    expiry TEXT NOT NULL CONSTRAINT secrets_expiry_check CHECK (expiry IN ('exact', 'estimated', 'unknown', 'none')),
    rotated_at TEXT,
    CONSTRAINT secrets_expiry_expires_at_check CHECK ((expires_at IS NOT NULL) = (expiry IN ('exact', 'estimated')))
);

CREATE UNIQUE INDEX secrets_project_id_name_key ON secrets (project_id, name) WHERE state <> 'deleted';
