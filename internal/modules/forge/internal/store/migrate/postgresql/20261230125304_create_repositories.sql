-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE repositories (
    id uuid DEFAULT uuidv7() CONSTRAINT repositories_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT repositories_revision_check CHECK (revision >= 1),
    project_id uuid NOT NULL,
    integration_id uuid NOT NULL,
    forge_connection_id uuid NOT NULL,
    forge_address text NOT NULL, -- the connection's, to keep each repository of a forge once
    external_id text NOT NULL CONSTRAINT repositories_external_id_check CHECK (octet_length(external_id) BETWEEN 1 AND 64),
    name text NOT NULL CONSTRAINT repositories_name_check CHECK (octet_length(name) BETWEEN 1 AND 255),
    address text NOT NULL CONSTRAINT repositories_address_check CHECK (octet_length(address) BETWEEN 1 AND 2048),
    default_branch text CONSTRAINT repositories_default_branch_check CHECK (octet_length(default_branch) BETWEEN 1 AND 255), -- null: nobody has read it yet
    CONSTRAINT repositories_integration_id_project_id_forge_connection_id_fkey FOREIGN KEY (integration_id, project_id, forge_connection_id) REFERENCES integrations (id, project_id, forge_connection_id),
    CONSTRAINT repositories_forge_connection_id_forge_address_fkey FOREIGN KEY (forge_connection_id, forge_address) REFERENCES forge_connections (id, address),
    CONSTRAINT repositories_forge_address_external_id_key UNIQUE (forge_address, external_id),
    CONSTRAINT repositories_id_project_id_key UNIQUE (id, project_id),
    CONSTRAINT repositories_id_integration_id_key UNIQUE (id, integration_id)
);
CREATE INDEX repositories_forge_connection_id_idx ON repositories (forge_connection_id);
CREATE INDEX repositories_integration_id_idx ON repositories (integration_id);
CREATE INDEX repositories_project_id_idx ON repositories (project_id);
