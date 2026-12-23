-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE workloads (
    id uuid DEFAULT uuidv7() CONSTRAINT workloads_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL CONSTRAINT workloads_project_id_fkey REFERENCES projects (id),
    type TEXT NOT NULL CONSTRAINT workloads_type_check CHECK (type IN ('empty', 'job', 'agent', 'app', 'worker')),
    state TEXT NOT NULL DEFAULT 'provisioning'
        CONSTRAINT workloads_state_check CHECK (state IN ('provisioning', 'created', 'idle', 'busy', 'exited', 'terminating', 'terminated', 'lost')),
    workspace_id uuid CONSTRAINT workloads_workspace_id_fkey REFERENCES workspaces (id),
    lease_generation bigint NOT NULL DEFAULT 0 CONSTRAINT workloads_lease_generation_check CHECK (lease_generation >= 0),
    terminated_at timestamptz,
    spec_document jsonb NOT NULL CONSTRAINT workloads_spec_document_check CHECK (jsonb_typeof(spec_document) = 'object'),
    status_document jsonb NOT NULL CONSTRAINT workloads_status_document_check CHECK (jsonb_typeof(status_document) = 'object'),
    architecture TEXT
);

CREATE INDEX workloads_project_id_idx ON workloads (project_id);
CREATE INDEX workloads_workspace_id_idx ON workloads (workspace_id);
CREATE UNIQUE INDEX workloads_workspace_id_key ON workloads (workspace_id)
    WHERE workspace_id IS NOT NULL AND state NOT IN ('terminated', 'lost');
