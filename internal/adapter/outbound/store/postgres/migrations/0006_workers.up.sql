-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS workers (
    id uuid DEFAULT uuidv7() CONSTRAINT workers_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1,
    name text NOT NULL,
    state text NOT NULL DEFAULT 'active' CONSTRAINT workers_state_check CHECK (state IN ('active', 'cordoned', 'draining', 'revoked')),
    os text NOT NULL CONSTRAINT workers_os_check CHECK (os IN ('linux', 'macos', 'windows')),
    architecture text NOT NULL CONSTRAINT workers_architecture_check CHECK (architecture IN ('amd64', 'arm64')),
    vmm text NOT NULL CONSTRAINT workers_vmm_check CHECK (vmm IN ('vz', 'cloud-hypervisor', 'hcs')),
    enrollment_public_key bytea,
    revoked_at timestamptz,
    status_document jsonb NOT NULL DEFAULT '{}' CONSTRAINT workers_status_document_check CHECK (jsonb_typeof(status_document) = 'object'),
    CONSTRAINT workers_state_revoked_at_check CHECK ((state = 'revoked') = (revoked_at IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS workers_name_key ON workers (name) WHERE state <> 'revoked';
CREATE INDEX IF NOT EXISTS workers_state_os_architecture_idx ON workers (state, os, architecture);
