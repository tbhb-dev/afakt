-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The records of workers and their certificates have no secret, so secret_id and
-- version may be empty now. Still no column has room for a secret value: each new
-- one holds an ID, a number, an address, a hash, a worker's name, or a word of at
-- most 40 characters.
ALTER TABLE audit_events
    ALTER COLUMN secret_id DROP NOT NULL,
    ALTER COLUMN version DROP NOT NULL,
    ADD COLUMN worker_id uuid,
    ADD COLUMN worker_token_id uuid,
    ADD COLUMN name text CONSTRAINT audit_events_name_check CHECK (length(name) <= 63 AND name ~ '^[a-z][a-z0-9-]*$'),
    ADD COLUMN address text CONSTRAINT audit_events_address_check CHECK (length(address) BETWEEN 2 AND 45 AND address ~ '^[0-9a-f.:]+$'),
    ADD COLUMN key_sha256 text CONSTRAINT audit_events_key_sha256_check CHECK (key_sha256 ~ '^[0-9a-f]{64}$'),
    ADD COLUMN serial text CONSTRAINT audit_events_serial_check CHECK (serial ~ '^[0-9a-f]{1,40}$'),
    ADD COLUMN rule text CONSTRAINT audit_events_rule_check CHECK (length(rule) <= 40 AND rule ~ '^[a-z][a-z0-9-]*$'), -- null: nothing was refused
    ADD COLUMN count bigint CONSTRAINT audit_events_count_check CHECK (count >= 1),
    ADD CONSTRAINT audit_events_secret_check CHECK (
        (secret_id IS NULL) = (version IS NULL)
        AND (secret_id IS NOT NULL OR action !~ '^secrets[.]')),
    ADD CONSTRAINT audit_events_refusal_check CHECK (count IS NULL OR rule IS NOT NULL);
