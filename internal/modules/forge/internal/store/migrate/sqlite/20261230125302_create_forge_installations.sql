-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE forge_installations (
    id TEXT NOT NULL CONSTRAINT forge_installations_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1 CONSTRAINT forge_installations_revision_check CHECK (revision >= 1),
    forge_connection_id TEXT NOT NULL CONSTRAINT forge_installations_forge_connection_id_fkey REFERENCES forge_connections (id),
    external_id TEXT NOT NULL CONSTRAINT forge_installations_external_id_check CHECK (length(CAST(external_id AS BLOB)) BETWEEN 1 AND 64),
    account_name TEXT NOT NULL CONSTRAINT forge_installations_account_name_check CHECK (length(CAST(account_name AS BLOB)) BETWEEN 1 AND 255),
    state TEXT NOT NULL CONSTRAINT forge_installations_state_check CHECK (state IN ('active', 'removed')), -- a removed one is never deleted
    CONSTRAINT forge_installations_forge_connection_id_external_id_key UNIQUE (forge_connection_id, external_id),
    CONSTRAINT forge_installations_id_forge_connection_id_key UNIQUE (id, forge_connection_id)
);
