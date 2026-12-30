-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE repositories (
    id TEXT NOT NULL CONSTRAINT repositories_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1 CONSTRAINT repositories_revision_check CHECK (revision >= 1),
    project_id TEXT NOT NULL,
    integration_id TEXT NOT NULL,
    forge_connection_id TEXT NOT NULL,
    forge_address TEXT NOT NULL, -- the connection's, to keep each repository of a forge once
    external_id TEXT NOT NULL CONSTRAINT repositories_external_id_check CHECK (length(CAST(external_id AS BLOB)) BETWEEN 1 AND 64),
    name TEXT NOT NULL CONSTRAINT repositories_name_check CHECK (length(CAST(name AS BLOB)) BETWEEN 1 AND 255),
    address TEXT NOT NULL CONSTRAINT repositories_address_check CHECK (length(CAST(address AS BLOB)) BETWEEN 1 AND 2048),
    default_branch TEXT CONSTRAINT repositories_default_branch_check CHECK (length(CAST(default_branch AS BLOB)) BETWEEN 1 AND 255), -- null: nobody has read it yet
    CONSTRAINT repositories_integration_id_project_id_forge_connection_id_fkey FOREIGN KEY (integration_id, project_id, forge_connection_id) REFERENCES integrations (id, project_id, forge_connection_id),
    CONSTRAINT repositories_forge_connection_id_forge_address_fkey FOREIGN KEY (forge_connection_id, forge_address) REFERENCES forge_connections (id, address),
    CONSTRAINT repositories_forge_address_external_id_key UNIQUE (forge_address, external_id),
    CONSTRAINT repositories_id_project_id_key UNIQUE (id, project_id),
    CONSTRAINT repositories_id_integration_id_key UNIQUE (id, integration_id)
);
CREATE INDEX repositories_forge_connection_id_idx ON repositories (forge_connection_id);
CREATE INDEX repositories_integration_id_idx ON repositories (integration_id);
CREATE INDEX repositories_project_id_idx ON repositories (project_id);
