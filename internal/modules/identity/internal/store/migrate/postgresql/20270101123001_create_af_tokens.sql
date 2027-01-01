-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- A token is the subject of a bearer token, so its id is a random version 4 UUID.
-- Neither the signed token nor a hash of it is here. used_at, af_sign_in_id, key_sha256
-- and computer_name are NULL until a sign-in has used the token.
-- af_sign_in_id has no foreign key on purpose. A used token stays used, so its row and
-- these fields have to stay when the sign-in is deleted: a key would either refuse the
-- deletion, or take the row or the fields along.
CREATE TABLE af_tokens (
    id uuid CONSTRAINT af_tokens_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    af_sign_in_id uuid,
    key_sha256 text CONSTRAINT af_tokens_key_sha256_check CHECK (length(key_sha256) = 64),
    computer_name text CONSTRAINT af_tokens_computer_name_check CHECK (computer_name ~ '^[a-z0-9.-]{1,63}$'),
    CONSTRAINT af_tokens_used_check CHECK (
        (used_at IS NULL) = (af_sign_in_id IS NULL)
        AND (used_at IS NULL) = (key_sha256 IS NULL)
        AND (used_at IS NULL) = (computer_name IS NULL))
);
