-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The one row is this database itself. Its ID is part of the name of every
-- secret value, so that servers with different databases can share a store.
CREATE TABLE deployments (
    id TEXT NOT NULL CONSTRAINT deployments_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    is_only INTEGER NOT NULL DEFAULT 1 CONSTRAINT deployments_is_only_key UNIQUE,
    CONSTRAINT deployments_is_only_check CHECK (is_only = 1)
);

-- SQLite has no uuidv7(), so this writes a TypeID digit by digit, five bits each.
-- The first ten hold the time in milliseconds. The rest is random, except for the
-- UUID's version in digit 10 and its variant in digit 13, counted from 0.
WITH RECURSIVE
clock (ms) AS (SELECT CAST(unixepoch('subsec') * 1000 AS INTEGER)),
suffix (length, digits) AS (
    SELECT 0, ''
    UNION ALL
    SELECT length + 1, digits || substr('0123456789abcdefghjkmnpqrstvwxyz', 1 + CASE
        WHEN length < 10 THEN (ms >> (5 * (9 - length))) & 31
        WHEN length = 10 THEN 14 | (random() & 1)
        WHEN length = 13 THEN 8 | (random() & 19)
        ELSE random() & 31
    END, 1)
    FROM suffix, clock WHERE length < 26
)
INSERT INTO deployments (id) SELECT 'deployment_' || digits FROM suffix WHERE length = 26;
