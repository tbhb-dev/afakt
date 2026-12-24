-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE llm_profiles (
    id uuid DEFAULT uuidv7() CONSTRAINT llm_profiles_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT llm_profiles_revision_check CHECK (revision >= 1),
    project_id uuid NOT NULL CONSTRAINT llm_profiles_project_id_fkey REFERENCES projects (id),
    provider TEXT NOT NULL CONSTRAINT llm_profiles_provider_check CHECK (
        provider IN ('claude-code', 'codex', 'agy', 'anthropic-api', 'openai-api', 'gemini-api')),
    name TEXT NOT NULL CONSTRAINT llm_profiles_name_check CHECK (name ~ '^[a-z][a-z0-9-]{0,62}$'),
    secret_id uuid NOT NULL CONSTRAINT llm_profiles_secret_id_fkey REFERENCES secrets (id),
    CONSTRAINT llm_profiles_project_id_provider_name_key UNIQUE (project_id, provider, name)
);

CREATE INDEX llm_profiles_secret_id_idx ON llm_profiles (secret_id);
