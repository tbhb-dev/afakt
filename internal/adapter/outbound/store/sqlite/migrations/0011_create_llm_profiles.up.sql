-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE llm_profiles (
    id TEXT NOT NULL CONSTRAINT llm_profiles_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1 CONSTRAINT llm_profiles_revision_check CHECK (revision >= 1),
    project_id TEXT NOT NULL CONSTRAINT llm_profiles_project_id_fkey REFERENCES projects (id),
    provider TEXT NOT NULL CONSTRAINT llm_profiles_provider_check CHECK (
        provider IN ('claude-code', 'codex', 'agy', 'anthropic-api', 'openai-api', 'gemini-api')),
    name TEXT NOT NULL CONSTRAINT llm_profiles_name_check CHECK (length(name) <= 63 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    secret_id TEXT NOT NULL CONSTRAINT llm_profiles_secret_id_fkey REFERENCES secrets (id),
    CONSTRAINT llm_profiles_project_id_provider_name_key UNIQUE (project_id, provider, name)
);

CREATE INDEX llm_profiles_secret_id_idx ON llm_profiles (secret_id);
