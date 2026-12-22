-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS workers (
    id TEXT NOT NULL CONSTRAINT workers_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL DEFAULT 1,
    name TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'active' CONSTRAINT workers_state_check CHECK (state IN ('active', 'cordoned', 'draining', 'revoked')),
    os TEXT NOT NULL CONSTRAINT workers_os_check CHECK (os IN ('linux', 'macos', 'windows')),
    architecture TEXT NOT NULL CONSTRAINT workers_architecture_check CHECK (architecture IN ('amd64', 'arm64')),
    vmm TEXT NOT NULL CONSTRAINT workers_vmm_check CHECK (vmm IN ('vz', 'cloud-hypervisor', 'hcs')),
    enrollment_public_key BLOB,
    revoked_at TEXT,
    status_document TEXT NOT NULL DEFAULT '{}' CONSTRAINT workers_status_document_check CHECK (json_valid(status_document) AND json_type(status_document) = 'object'),
    CONSTRAINT workers_state_revoked_at_check CHECK ((state = 'revoked') = (revoked_at IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS workers_name_key ON workers (name) WHERE state <> 'revoked';
CREATE INDEX IF NOT EXISTS workers_state_os_architecture_idx ON workers (state, os, architecture);
