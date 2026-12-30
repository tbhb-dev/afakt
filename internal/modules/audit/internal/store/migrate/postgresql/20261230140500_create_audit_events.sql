-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- No column has room for a secret value: each one holds a number, a time, an ID,
-- or a word of at most 32 characters, except actor, which is shorter than any
-- credential. No ID has a foreign key: the records are other modules', and an
-- event can precede its record.
CREATE TABLE audit_events (
    id uuid DEFAULT uuidv7() CONSTRAINT audit_events_pkey PRIMARY KEY,
    sequence bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT audit_events_sequence_key UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    action text NOT NULL CONSTRAINT audit_events_action_check CHECK (length(action) <= 32 AND action ~ '^[a-z0-9]+([.-][a-z0-9]+)*$'),
    kind text NOT NULL CONSTRAINT audit_events_kind_check CHECK (kind IN ('after', 'change', 'hand-over', 'act')),
    secret_id uuid NOT NULL,
    version bigint NOT NULL CONSTRAINT audit_events_version_check CHECK (version >= 1),
    actor text CONSTRAINT audit_events_actor_check CHECK (length(actor) BETWEEN 1 AND 32), -- null: nobody asked
    grant_id uuid, -- null: the event isn't about a grant
    part text CONSTRAINT audit_events_part_check CHECK (length(part) <= 32 AND part ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    purpose text CONSTRAINT audit_events_purpose_check CHECK (length(purpose) <= 32 AND purpose ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    launch_id uuid, -- null: the grant is for no launch
    CONSTRAINT audit_events_grant_check CHECK (
        (grant_id IS NULL) = (part IS NULL) AND (grant_id IS NULL) = (purpose IS NULL)
        AND (launch_id IS NULL OR grant_id IS NOT NULL))
);

CREATE INDEX audit_events_secret_id_sequence_idx ON audit_events (secret_id, sequence);
CREATE INDEX audit_events_created_at_idx ON audit_events (created_at);

-- +goose StatementBegin
CREATE FUNCTION refuse_audit_event_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER audit_events_append_only BEFORE UPDATE OR DELETE OR TRUNCATE
    ON audit_events FOR EACH STATEMENT EXECUTE FUNCTION refuse_audit_event_change();
-- +goose StatementEnd
