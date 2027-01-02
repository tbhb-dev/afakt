-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- No column has room for a secret value: each one holds a number, a time, an ID,
-- or a word of at most 32 characters, except actor, which is shorter than any
-- credential. length() and GLOB stop at a NUL, so no text has one. No ID has a
-- foreign key: the records are other modules', and an event can precede its
-- record.
CREATE TABLE audit_events (
    sequence INTEGER NOT NULL CONSTRAINT audit_events_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now'))
        CONSTRAINT audit_events_created_at_check CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
    action TEXT NOT NULL CONSTRAINT audit_events_action_check CHECK (length(action) <= 32 AND instr(action, char(0)) = 0 AND action GLOB '[a-z0-9]*' AND action NOT GLOB '*[^a-z0-9.-]*' AND action NOT GLOB '*[.-]' AND action NOT GLOB '*[.-][.-]*'),
    kind TEXT NOT NULL CONSTRAINT audit_events_kind_check CHECK (kind IN ('after', 'change', 'hand-over', 'act')),
    secret_id TEXT NOT NULL CONSTRAINT audit_events_secret_id_check CHECK (length(secret_id) = 33 AND secret_id GLOB 'secret_[0-7]*' AND substr(secret_id, 8) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    version INTEGER NOT NULL CONSTRAINT audit_events_version_check CHECK (version >= 1),
    actor TEXT CONSTRAINT audit_events_actor_check CHECK (length(actor) BETWEEN 1 AND 32 AND instr(actor, char(0)) = 0), -- null: nobody asked
    grant_id TEXT CONSTRAINT audit_events_grant_id_check CHECK (length(grant_id) = 32 AND grant_id GLOB 'grant_[0-7]*' AND substr(grant_id, 7) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'), -- null: the event isn't about a grant
    part TEXT CONSTRAINT audit_events_part_check CHECK (length(part) <= 32 AND instr(part, char(0)) = 0 AND part GLOB '[a-z0-9]*' AND part NOT GLOB '*[^a-z0-9-]*' AND part NOT GLOB '*-' AND part NOT GLOB '*--*'),
    purpose TEXT CONSTRAINT audit_events_purpose_check CHECK (length(purpose) <= 32 AND instr(purpose, char(0)) = 0 AND purpose GLOB '[a-z0-9]*' AND purpose NOT GLOB '*[^a-z0-9-]*' AND purpose NOT GLOB '*-' AND purpose NOT GLOB '*--*'),
    launch_id TEXT CONSTRAINT audit_events_launch_id_check CHECK (length(launch_id) = 39 AND launch_id GLOB 'agent_launch_[0-7]*' AND substr(launch_id, 14) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'), -- null: the grant is for no launch
    CONSTRAINT audit_events_grant_check CHECK (
        (grant_id IS NULL) = (part IS NULL) AND (grant_id IS NULL) = (purpose IS NULL)
        AND (launch_id IS NULL OR grant_id IS NOT NULL))
) STRICT;

CREATE INDEX audit_events_secret_id_sequence_idx ON audit_events (secret_id, sequence);
CREATE INDEX audit_events_created_at_idx ON audit_events (created_at);

-- +goose StatementBegin
CREATE TRIGGER audit_events_update BEFORE UPDATE ON audit_events
BEGIN SELECT RAISE(ABORT, 'audit_events is append-only'); END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER audit_events_delete BEFORE DELETE ON audit_events
BEGIN SELECT RAISE(ABORT, 'audit_events is append-only'); END;
-- +goose StatementEnd
-- +goose StatementBegin
-- INSERT OR REPLACE would otherwise delete without the delete trigger.
CREATE TRIGGER audit_events_replace BEFORE INSERT ON audit_events
WHEN EXISTS (SELECT 1 FROM audit_events WHERE sequence = NEW.sequence)
BEGIN SELECT RAISE(ABORT, 'audit_events is append-only'); END;
-- +goose StatementEnd
