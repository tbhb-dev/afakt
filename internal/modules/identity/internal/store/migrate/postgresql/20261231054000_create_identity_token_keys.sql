-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The public halves of the keys that sign tokens. Each private key is in the secret store.
CREATE TABLE identity_token_keys (
    id uuid DEFAULT uuidv7() CONSTRAINT identity_token_keys_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    key_id text NOT NULL CONSTRAINT identity_token_keys_key_id_key UNIQUE,
    public_key bytea NOT NULL
);
