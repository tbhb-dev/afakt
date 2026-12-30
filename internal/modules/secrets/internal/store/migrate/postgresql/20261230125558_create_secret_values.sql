-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The values of secrets, on a server with a key file. The cipher
-- covers item_key, so a value doesn't open in another row.
CREATE TABLE secret_values (
    item_key text CONSTRAINT secret_values_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    key_id text NOT NULL,
    value_sealed bytea NOT NULL
);
