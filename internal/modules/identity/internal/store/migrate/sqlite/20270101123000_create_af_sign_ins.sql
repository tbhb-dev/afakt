-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The current sign-ins of af. Each id is the version 5 UUID that af derived from its
-- computer and user, as RFC 0027 has it, so that the next sign-in finds its row.
CREATE TABLE af_sign_ins (
    id TEXT NOT NULL CONSTRAINT af_sign_ins_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    signed_in_at TEXT NOT NULL,
    key_sha256 TEXT NOT NULL CONSTRAINT af_sign_ins_key_sha256_check CHECK (length(key_sha256) = 64),
    computer_name TEXT NOT NULL CONSTRAINT af_sign_ins_computer_name_check CHECK (
        length(computer_name) BETWEEN 1 AND 63 AND instr(computer_name, char(0)) = 0
        AND computer_name NOT GLOB '*[^a-z0-9.-]*')
);
