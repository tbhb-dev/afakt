-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The names sort and compare by their bytes, whatever the database's language is.
CREATE TABLE projects (
    id uuid DEFAULT uuidv7() CONSTRAINT projects_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1,
    name text COLLATE "C" NOT NULL CONSTRAINT projects_name_key UNIQUE,
    CONSTRAINT projects_name_check CHECK (length(name) <= 63 AND name ~ '^[a-z0-9]+(-[a-z0-9]+)*$')
);
