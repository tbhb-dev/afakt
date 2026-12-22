-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS workload_execs (
    id uuid DEFAULT uuidv7() CONSTRAINT workload_execs_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    workload_id uuid NOT NULL CONSTRAINT workload_execs_workload_id_fkey REFERENCES workloads (id) ON DELETE CASCADE,
    -- Agent launches and debug containers have no relational tables yet.
    agent_launch_id uuid,
    container text NOT NULL CONSTRAINT workload_execs_container_check CHECK (container IN ('workload', 'editor', 'debug')),
    debug_container_id uuid,
    state text NOT NULL CONSTRAINT workload_execs_state_check CHECK (state IN ('starting', 'running', 'exited', 'failed', 'lost')),
    spec_document jsonb NOT NULL CONSTRAINT workload_execs_spec_document_check CHECK (jsonb_typeof(spec_document) = 'object'),
    exit_code integer,
    exit_signal text,
    reason text,
    ended_at timestamptz,
    trace_id text,
    CONSTRAINT workload_execs_container_debug_check CHECK ((container = 'debug') = (debug_container_id IS NOT NULL)),
    CONSTRAINT workload_execs_state_ended_check CHECK ((state IN ('exited', 'failed', 'lost')) = (ended_at IS NOT NULL)),
    CONSTRAINT workload_execs_exit_check CHECK ((state = 'exited') = (exit_code IS NOT NULL OR exit_signal IS NOT NULL)),
    CONSTRAINT workload_execs_reason_check CHECK ((state IN ('failed', 'lost')) = (reason IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS workload_execs_workload_id_created_at_idx ON workload_execs (workload_id, created_at);
