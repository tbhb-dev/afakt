-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE integrations (
    id uuid DEFAULT uuidv7() CONSTRAINT integrations_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT integrations_revision_check CHECK (revision >= 1),
    project_id uuid NOT NULL CONSTRAINT integrations_project_id_fkey REFERENCES projects (id),
    forge_connection_id uuid NOT NULL,
    forge_installation_id uuid NOT NULL,
    CONSTRAINT integrations_forge_installation_id_forge_connection_id_fkey FOREIGN KEY (forge_installation_id, forge_connection_id) REFERENCES forge_installations (id, forge_connection_id),
    CONSTRAINT integrations_project_id_forge_installation_id_key UNIQUE (project_id, forge_installation_id),
    CONSTRAINT integrations_id_project_id_forge_connection_id_key UNIQUE (id, project_id, forge_connection_id)
);
CREATE INDEX integrations_forge_installation_id_idx ON integrations (forge_installation_id);
