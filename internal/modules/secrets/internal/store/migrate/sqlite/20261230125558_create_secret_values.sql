-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The values of secrets, on a server with a key file. The cipher
-- covers item_key, so a value doesn't open in another row.
CREATE TABLE secret_values (
    item_key TEXT NOT NULL CONSTRAINT secret_values_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    key_id TEXT NOT NULL,
    value_sealed BLOB NOT NULL
);
