-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE forge_connections (
    id TEXT NOT NULL CONSTRAINT forge_connections_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1 CONSTRAINT forge_connections_revision_check CHECK (revision >= 1),
    kind TEXT NOT NULL CONSTRAINT forge_connections_kind_check CHECK (length(kind) BETWEEN 1 AND 63 AND instr(kind, char(0)) = 0 AND kind NOT GLOB '*[^a-z0-9-]*' AND kind NOT LIKE '-%' AND kind NOT LIKE '%-' AND kind NOT LIKE '%--%'),
    address TEXT NOT NULL CONSTRAINT forge_connections_address_check CHECK (length(CAST(address AS BLOB)) BETWEEN 1 AND 2048),
    CONSTRAINT forge_connections_address_key UNIQUE (address),
    CONSTRAINT forge_connections_id_address_key UNIQUE (id, address)
);
