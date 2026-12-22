-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS idempotency_keys (
    id TEXT NOT NULL CONSTRAINT idempotency_keys_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    -- A writer prefixes each key with its caller's scope.
    key TEXT NOT NULL CONSTRAINT idempotency_keys_key_key UNIQUE,
    request_sha256 TEXT NOT NULL CONSTRAINT idempotency_keys_request_sha256_check CHECK (length(request_sha256) = 64 AND request_sha256 NOT GLOB '*[^0-9a-f]*'),
    state TEXT NOT NULL CONSTRAINT idempotency_keys_state_check CHECK (state IN ('in-flight', 'completed')),
    locked_until TEXT,
    response_status INTEGER,
    response_document TEXT CONSTRAINT idempotency_keys_response_document_check CHECK (response_document IS NULL OR (json_valid(response_document) AND json_type(response_document) = 'object')),
    expires_at TEXT NOT NULL,
    CONSTRAINT idempotency_keys_key_check CHECK (length(key) BETWEEN 1 AND 255),
    CONSTRAINT idempotency_keys_state_lock_check CHECK ((state = 'in-flight') = (locked_until IS NOT NULL)),
    CONSTRAINT idempotency_keys_state_response_check CHECK ((state = 'completed' AND response_status IS NOT NULL AND response_document IS NOT NULL)
        OR (state = 'in-flight' AND response_status IS NULL AND response_document IS NULL))
);

CREATE INDEX IF NOT EXISTS idempotency_keys_expires_at_idx ON idempotency_keys (expires_at);
