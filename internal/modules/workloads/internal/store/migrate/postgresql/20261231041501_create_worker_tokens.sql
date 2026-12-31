-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- A token is the subject of a bearer token, so its id is a random version 4 UUID.
-- Neither the signed token nor a hash of it is here. used_at, worker_id and
-- lasting_public_key are NULL until a worker has joined with the token.
CREATE TABLE worker_tokens (
    id uuid CONSTRAINT worker_tokens_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    worker_id uuid CONSTRAINT worker_tokens_worker_id_fkey REFERENCES workers (id),
    lasting_public_key bytea,
    CONSTRAINT worker_tokens_used_check CHECK (
        (used_at IS NULL) = (worker_id IS NULL)
        AND (used_at IS NULL) = (lasting_public_key IS NULL))
);

CREATE INDEX worker_tokens_worker_id_idx ON worker_tokens (worker_id);
