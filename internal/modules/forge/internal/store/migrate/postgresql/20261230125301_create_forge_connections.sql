-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE forge_connections (
    id uuid DEFAULT uuidv7() CONSTRAINT forge_connections_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT forge_connections_revision_check CHECK (revision >= 1),
    kind text NOT NULL CONSTRAINT forge_connections_kind_check CHECK (length(kind) <= 63 AND kind ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    address text NOT NULL CONSTRAINT forge_connections_address_check CHECK (octet_length(address) BETWEEN 1 AND 2048),
    CONSTRAINT forge_connections_address_key UNIQUE (address),
    CONSTRAINT forge_connections_id_address_key UNIQUE (id, address)
);
