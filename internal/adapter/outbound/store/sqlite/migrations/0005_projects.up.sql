-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS projects (
    id TEXT NOT NULL CONSTRAINT projects_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1,
    name TEXT NOT NULL CONSTRAINT projects_name_key UNIQUE,
    CONSTRAINT projects_name_check CHECK (length(name) BETWEEN 1 AND 63 AND name NOT GLOB '*[^a-z0-9-]*' AND name NOT LIKE '-%' AND name NOT LIKE '%-' AND name NOT LIKE '%--%')
);

INSERT INTO projects (id, name) VALUES ('project_01kc000000e008000000000001', 'default')
    ON CONFLICT (name) DO NOTHING;
