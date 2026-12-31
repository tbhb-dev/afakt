-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The one row is the server's authority. Its key is in the secret store.
CREATE TABLE identity_authorities (
    id uuid DEFAULT uuidv7() CONSTRAINT identity_authorities_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    is_only boolean NOT NULL DEFAULT true CONSTRAINT identity_authorities_is_only_key UNIQUE,
    trust_domain text NOT NULL CONSTRAINT identity_authorities_trust_domain_check CHECK (octet_length(trust_domain) BETWEEN 1 AND 255),
    certificate bytea NOT NULL,
    bundle_sequence bigint NOT NULL CONSTRAINT identity_authorities_bundle_sequence_check CHECK (bundle_sequence >= 1),
    CONSTRAINT identity_authorities_is_only_check CHECK (is_only)
);
