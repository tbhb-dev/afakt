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
    id TEXT NOT NULL CONSTRAINT af_tokens_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    expires_at TEXT NOT NULL,
    used_at TEXT,
    af_sign_in_id TEXT,
    key_sha256 TEXT CONSTRAINT af_tokens_key_sha256_check CHECK (length(key_sha256) = 64),
    computer_name TEXT CONSTRAINT af_tokens_computer_name_check CHECK (
        length(computer_name) BETWEEN 1 AND 63 AND instr(computer_name, char(0)) = 0
        AND computer_name NOT GLOB '*[^a-z0-9.-]*'),
    CONSTRAINT af_tokens_used_check CHECK (
        (used_at IS NULL) = (af_sign_in_id IS NULL)
        AND (used_at IS NULL) = (key_sha256 IS NULL)
        AND (used_at IS NULL) = (computer_name IS NULL))
);
