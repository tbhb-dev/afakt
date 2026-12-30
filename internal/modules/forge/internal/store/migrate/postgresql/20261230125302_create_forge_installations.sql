-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE forge_installations (
    id uuid DEFAULT uuidv7() CONSTRAINT forge_installations_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT forge_installations_revision_check CHECK (revision >= 1),
    forge_connection_id uuid NOT NULL CONSTRAINT forge_installations_forge_connection_id_fkey REFERENCES forge_connections (id),
    external_id text NOT NULL CONSTRAINT forge_installations_external_id_check CHECK (octet_length(external_id) BETWEEN 1 AND 64),
    account_name text NOT NULL CONSTRAINT forge_installations_account_name_check CHECK (octet_length(account_name) BETWEEN 1 AND 255),
    state text NOT NULL CONSTRAINT forge_installations_state_check CHECK (state IN ('active', 'removed')), -- a removed one is never deleted
    CONSTRAINT forge_installations_forge_connection_id_external_id_key UNIQUE (forge_connection_id, external_id),
    CONSTRAINT forge_installations_id_forge_connection_id_key UNIQUE (id, forge_connection_id)
);
