-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The one row is this database itself. Its ID is part of the name of every
-- secret value, so that servers with different databases can share a store.
CREATE TABLE deployments (
    id uuid DEFAULT uuidv7() CONSTRAINT deployments_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    is_only boolean NOT NULL DEFAULT true CONSTRAINT deployments_is_only_key UNIQUE,
    CONSTRAINT deployments_is_only_check CHECK (is_only)
);

INSERT INTO deployments DEFAULT VALUES;
