-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE forge_providers (
    id uuid DEFAULT uuidv7() CONSTRAINT forge_providers_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CONSTRAINT forge_providers_revision_check CHECK (revision >= 1),
    kind text NOT NULL CONSTRAINT forge_providers_kind_check CHECK (length(kind) <= 63 AND kind ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    address text NOT NULL CONSTRAINT forge_providers_address_check CHECK (octet_length(address) BETWEEN 1 AND 2048),
    external_id text NOT NULL CONSTRAINT forge_providers_external_id_check CHECK (octet_length(external_id) BETWEEN 1 AND 64),
    CONSTRAINT forge_providers_address_external_id_key UNIQUE (address, external_id),
    CONSTRAINT forge_providers_id_address_key UNIQUE (id, address)
);
