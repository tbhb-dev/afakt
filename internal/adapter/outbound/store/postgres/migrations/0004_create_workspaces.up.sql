-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE workspaces (
    id uuid DEFAULT uuidv7() CONSTRAINT workspaces_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL CONSTRAINT workspaces_project_id_fkey REFERENCES projects (id),
    -- The repository table and the cache worker's foreign key aren't here yet.
    repository_id uuid,
    state TEXT NOT NULL DEFAULT 'preparing'
        CONSTRAINT workspaces_state_check CHECK (state IN ('preparing', 'attached', 'parking', 'parked', 'resuming', 'released', 'lost')),
    disk_generation bigint NOT NULL DEFAULT 0 CONSTRAINT workspaces_disk_generation_check CHECK (disk_generation >= 0),
    image_digest TEXT,
    architecture TEXT,
    cache_worker_id uuid,
    disk_key_encrypted bytea,
    disk_key_id TEXT NOT NULL,
    released_at timestamptz,
    spec_document jsonb NOT NULL CONSTRAINT workspaces_spec_document_check CHECK (jsonb_typeof(spec_document) = 'object'),
    status_document jsonb NOT NULL DEFAULT '{}' CONSTRAINT workspaces_status_document_check CHECK (jsonb_typeof(status_document) = 'object'),
    CONSTRAINT workspaces_repository_id_image_digest_check CHECK (repository_id IS NOT NULL OR image_digest IS NULL),
    CONSTRAINT workspaces_state_released_at_check CHECK ((state = 'released') = (released_at IS NOT NULL))
);

CREATE INDEX workspaces_project_id_idx ON workspaces (project_id);
CREATE INDEX workspaces_image_digest_idx ON workspaces (image_digest)
    WHERE image_digest IS NOT NULL AND state NOT IN ('released', 'lost');
