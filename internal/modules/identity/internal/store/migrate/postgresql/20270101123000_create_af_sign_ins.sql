-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The current sign-ins of af. Each id is the version 5 UUID that af derived from its
-- computer and user, as RFC 0027 has it, so that the next sign-in finds its row.
CREATE TABLE af_sign_ins (
    id uuid CONSTRAINT af_sign_ins_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    signed_in_at timestamptz NOT NULL,
    key_sha256 text NOT NULL CONSTRAINT af_sign_ins_key_sha256_check CHECK (length(key_sha256) = 64),
    computer_name text NOT NULL CONSTRAINT af_sign_ins_computer_name_check CHECK (computer_name ~ '^[a-z0-9.-]{1,63}$')
);
