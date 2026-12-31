-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The certificates of workers that the server issued and that haven't ended.
CREATE TABLE identity_certificates (
    id uuid DEFAULT uuidv7() CONSTRAINT identity_certificates_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    serial_number text NOT NULL CONSTRAINT identity_certificates_serial_number_key UNIQUE,
    worker_id text NOT NULL,
    key_sha256 text NOT NULL CONSTRAINT identity_certificates_key_sha256_check CHECK (length(key_sha256) = 64),
    valid_until timestamptz NOT NULL
);

CREATE INDEX identity_certificates_worker_id_idx ON identity_certificates (worker_id);
