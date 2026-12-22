-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS projects (
    id uuid DEFAULT uuidv7() CONSTRAINT projects_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1,
    name text NOT NULL CONSTRAINT projects_name_key UNIQUE,
    CONSTRAINT projects_name_check CHECK (length(name) <= 63 AND name ~ '^[a-z0-9]+(-[a-z0-9]+)*$')
);

INSERT INTO projects (id, name) VALUES ('019b0000-0000-7000-8000-000000000001', 'default')
    ON CONFLICT (name) DO NOTHING;
