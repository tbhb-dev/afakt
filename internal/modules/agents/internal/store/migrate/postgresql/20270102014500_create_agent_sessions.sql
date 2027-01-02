-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- ACP sessions, their launch attachments, and their turns. The project is another
-- module's record, so it has no foreign key. acp_session_id is NULL until session/new
-- returns. owner_id and owner_lease_until are NULL while no server owns the session.
CREATE TABLE agent_sessions (
    id uuid CONSTRAINT agent_sessions_pkey PRIMARY KEY,
    project_id uuid NOT NULL,
    acp_session_id text CONSTRAINT agent_sessions_acp_session_id_check CHECK (acp_session_id <> ''),
    owner_id text CONSTRAINT agent_sessions_owner_id_check CHECK (owner_id <> ''),
    owner_epoch bigint NOT NULL DEFAULT 0 CONSTRAINT agent_sessions_owner_epoch_check CHECK (owner_epoch >= 0),
    owner_lease_until timestamptz,
    control_size_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT agent_sessions_control_size_bytes_check CHECK (control_size_bytes >= 0),
    output_size_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT agent_sessions_output_size_bytes_check CHECK (output_size_bytes >= 0),
    control_last_seq bigint NOT NULL DEFAULT 0 CONSTRAINT agent_sessions_control_last_seq_check CHECK (control_last_seq >= 0),
    output_last_seq bigint NOT NULL DEFAULT 0 CONSTRAINT agent_sessions_output_last_seq_check CHECK (output_last_seq >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_sessions_owner_lease_check CHECK ((owner_id IS NULL) = (owner_lease_until IS NULL) AND (owner_id IS NULL OR owner_epoch >= 1))
);

CREATE INDEX agent_sessions_project_id_idx ON agent_sessions (project_id);

-- One row per stretch of a launch's time in a session. detached_at and detach_reason
-- are NULL while the attachment is open.
CREATE TABLE agent_launch_sessions (
    id uuid CONSTRAINT agent_launch_sessions_pkey PRIMARY KEY,
    agent_session_id uuid NOT NULL CONSTRAINT agent_launch_sessions_agent_session_id_fkey REFERENCES agent_sessions (id),
    agent_launch_id uuid NOT NULL CONSTRAINT agent_launch_sessions_agent_launch_id_fkey REFERENCES agent_launches (id),
    attached_at timestamptz NOT NULL DEFAULT now(),
    detached_at timestamptz,
    detach_reason text CONSTRAINT agent_launch_sessions_detach_reason_check CHECK (detach_reason <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_launch_sessions_detached_check CHECK ((detached_at IS NULL) = (detach_reason IS NULL))
);

CREATE INDEX agent_launch_sessions_agent_session_id_idx ON agent_launch_sessions (agent_session_id);
CREATE INDEX agent_launch_sessions_agent_launch_id_idx ON agent_launch_sessions (agent_launch_id);
CREATE UNIQUE INDEX agent_launch_sessions_agent_session_id_key ON agent_launch_sessions (agent_session_id) WHERE detached_at IS NULL;
CREATE UNIQUE INDEX agent_launch_sessions_agent_launch_id_key ON agent_launch_sessions (agent_launch_id) WHERE detached_at IS NULL;

-- One row per turn of an ACP session, numbered in order by turn_seq. ended_at is NULL
-- until the turn reaches a terminal state.
CREATE TABLE agent_session_turns (
    id uuid CONSTRAINT agent_session_turns_pkey PRIMARY KEY,
    agent_session_id uuid NOT NULL CONSTRAINT agent_session_turns_agent_session_id_fkey REFERENCES agent_sessions (id),
    agent_launch_id uuid NOT NULL CONSTRAINT agent_session_turns_agent_launch_id_fkey REFERENCES agent_launches (id),
    turn_seq bigint NOT NULL CONSTRAINT agent_session_turns_turn_seq_check CHECK (turn_seq >= 1),
    state text NOT NULL CONSTRAINT agent_session_turns_state_check CHECK (state IN ('delivering', 'running', 'cancelling', 'completed', 'cancelled', 'interrupted', 'failed')),
    control_size_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT agent_session_turns_control_size_bytes_check CHECK (control_size_bytes >= 0),
    output_size_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT agent_session_turns_output_size_bytes_check CHECK (output_size_bytes >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    CONSTRAINT agent_session_turns_agent_session_id_turn_seq_key UNIQUE (agent_session_id, turn_seq),
    CONSTRAINT agent_session_turns_end_check CHECK ((state IN ('completed', 'cancelled', 'interrupted', 'failed')) = (ended_at IS NOT NULL))
);

CREATE INDEX agent_session_turns_agent_launch_id_idx ON agent_session_turns (agent_launch_id);
