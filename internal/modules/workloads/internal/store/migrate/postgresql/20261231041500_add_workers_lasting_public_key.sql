-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- The public half of the key that a worker joined with. It's NULL for a worker
-- that registers with its first report.
ALTER TABLE workers ADD COLUMN lasting_public_key bytea;

CREATE UNIQUE INDEX workers_lasting_public_key_key ON workers (lasting_public_key)
    WHERE removed_at IS NULL;
