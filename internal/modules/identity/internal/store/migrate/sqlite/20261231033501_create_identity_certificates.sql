-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The certificates of workers that the server issued and that haven't ended.
CREATE TABLE identity_certificates (
    id TEXT NOT NULL CONSTRAINT identity_certificates_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    serial_number TEXT NOT NULL CONSTRAINT identity_certificates_serial_number_key UNIQUE,
    worker_id TEXT NOT NULL,
    key_sha256 TEXT NOT NULL CONSTRAINT identity_certificates_key_sha256_check CHECK (length(key_sha256) = 64),
    valid_until TEXT NOT NULL
);

CREATE INDEX identity_certificates_worker_id_idx ON identity_certificates (worker_id);
