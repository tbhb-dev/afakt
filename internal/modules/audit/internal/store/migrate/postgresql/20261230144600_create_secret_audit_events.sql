-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- No column has room for a secret value: each one holds a number, a time, an ID,
-- or one of a fixed set of words, except actor, which is shorter than any
-- credential. secret_id has no foreign key: an entry can precede its record.
CREATE TABLE secret_audit_events (
    id uuid DEFAULT uuidv7() CONSTRAINT secret_audit_events_pkey PRIMARY KEY,
    sequence bigint GENERATED ALWAYS AS IDENTITY CONSTRAINT secret_audit_events_sequence_key UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    event TEXT NOT NULL CONSTRAINT secret_audit_events_event_check CHECK (event IN ('secrets.create', 'secrets.grant')),
    secret_id uuid NOT NULL,
    version bigint NOT NULL CONSTRAINT secret_audit_events_version_check CHECK (version >= 1),
    actor TEXT CONSTRAINT secret_audit_events_actor_check CHECK (length(actor) BETWEEN 1 AND 32),
    grant_id uuid,
    part TEXT CONSTRAINT secret_audit_events_part_check CHECK (part IN ('llm-gateway', 'image-registry')),
    purpose TEXT CONSTRAINT secret_audit_events_purpose_check CHECK (purpose IN ('model-requests', 'profile-load', 'image-pull')),
    launch_id uuid,
    CONSTRAINT secret_audit_events_event_actor_check CHECK ((event = 'secrets.create') = (actor IS NOT NULL)),
    CONSTRAINT secret_audit_events_event_grant_check CHECK (
        (event = 'secrets.grant') = (grant_id IS NOT NULL) AND (event = 'secrets.grant') = (part IS NOT NULL)
        AND (event = 'secrets.grant') = (purpose IS NOT NULL)
        -- Without IS NOT NULL, this is NULL for an entry without a purpose, which a
        -- CHECK passes, so that such an entry could name a launch.
        AND (purpose IS NOT NULL AND purpose = 'model-requests') = (launch_id IS NOT NULL))
);

CREATE INDEX secret_audit_events_secret_id_sequence_idx ON secret_audit_events (secret_id, sequence);
CREATE INDEX secret_audit_events_created_at_idx ON secret_audit_events (created_at);

CREATE FUNCTION refuse_secret_audit_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'secret_audit_events is append-only';
END
$$;
CREATE TRIGGER secret_audit_events_append_only BEFORE UPDATE OR DELETE OR TRUNCATE
    ON secret_audit_events FOR EACH STATEMENT EXECUTE FUNCTION refuse_secret_audit_change();
