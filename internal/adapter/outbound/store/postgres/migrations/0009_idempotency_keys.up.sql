-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS idempotency_keys (
    id uuid DEFAULT uuidv7() CONSTRAINT idempotency_keys_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- A writer prefixes each key with its caller's scope.
    key text NOT NULL CONSTRAINT idempotency_keys_key_key UNIQUE,
    request_sha256 text NOT NULL CONSTRAINT idempotency_keys_request_sha256_check CHECK (request_sha256 ~ '^[0-9a-f]{64}$'),
    state text NOT NULL CONSTRAINT idempotency_keys_state_check CHECK (state IN ('in-flight', 'completed')),
    locked_until timestamptz,
    response_status integer,
    response_document jsonb CONSTRAINT idempotency_keys_response_document_check CHECK (jsonb_typeof(response_document) = 'object'),
    expires_at timestamptz NOT NULL,
    CONSTRAINT idempotency_keys_key_check CHECK (length(key) BETWEEN 1 AND 255),
    CONSTRAINT idempotency_keys_state_lock_check CHECK ((state = 'in-flight') = (locked_until IS NOT NULL)),
    CONSTRAINT idempotency_keys_state_response_check CHECK ((state = 'completed' AND response_status IS NOT NULL AND response_document IS NOT NULL)
        OR (state = 'in-flight' AND response_status IS NULL AND response_document IS NULL))
);

CREATE INDEX IF NOT EXISTS idempotency_keys_expires_at_idx ON idempotency_keys (expires_at);
