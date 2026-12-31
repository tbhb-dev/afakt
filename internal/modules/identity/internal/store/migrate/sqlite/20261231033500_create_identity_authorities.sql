-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The one row is the server's authority. Its key is in the secret store.
CREATE TABLE identity_authorities (
    id TEXT NOT NULL CONSTRAINT identity_authorities_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    is_only INTEGER NOT NULL DEFAULT 1 CONSTRAINT identity_authorities_is_only_key UNIQUE,
    trust_domain TEXT NOT NULL CONSTRAINT identity_authorities_trust_domain_check CHECK (length(CAST(trust_domain AS BLOB)) BETWEEN 1 AND 255),
    certificate BLOB NOT NULL,
    bundle_sequence INTEGER NOT NULL CONSTRAINT identity_authorities_bundle_sequence_check CHECK (bundle_sequence >= 1),
    CONSTRAINT identity_authorities_is_only_check CHECK (is_only = 1)
);
