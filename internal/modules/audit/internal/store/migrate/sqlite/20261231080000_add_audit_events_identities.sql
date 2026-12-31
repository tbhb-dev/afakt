-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The records of workers and their certificates have no secret, so secret_id and
-- version may be empty now. SQLite can't drop NOT NULL, so the table is made
-- again. Still no column has room for a secret value: each new one holds an ID, a
-- number, an address, a hash, a worker's name, or a word of at most 40
-- characters.
CREATE TABLE audit_events_next (
    sequence INTEGER NOT NULL CONSTRAINT audit_events_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now'))
        CONSTRAINT audit_events_created_at_check CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
    action TEXT NOT NULL CONSTRAINT audit_events_action_check CHECK (length(action) <= 32 AND instr(action, char(0)) = 0 AND action GLOB '[a-z0-9]*' AND action NOT GLOB '*[^a-z0-9.-]*' AND action NOT GLOB '*[.-]' AND action NOT GLOB '*[.-][.-]*'),
    kind TEXT NOT NULL CONSTRAINT audit_events_kind_check CHECK (kind IN ('after', 'change', 'hand-over', 'act')),
    secret_id TEXT CONSTRAINT audit_events_secret_id_check CHECK (length(secret_id) = 33 AND secret_id GLOB 'secret_[0-7]*' AND substr(secret_id, 8) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    version INTEGER CONSTRAINT audit_events_version_check CHECK (version >= 1),
    actor TEXT CONSTRAINT audit_events_actor_check CHECK (length(actor) BETWEEN 1 AND 32 AND instr(actor, char(0)) = 0), -- null: nobody asked
    grant_id TEXT CONSTRAINT audit_events_grant_id_check CHECK (length(grant_id) = 32 AND grant_id GLOB 'grant_[0-7]*' AND substr(grant_id, 7) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'), -- null: the event isn't about a grant
    part TEXT CONSTRAINT audit_events_part_check CHECK (length(part) <= 32 AND instr(part, char(0)) = 0 AND part GLOB '[a-z0-9]*' AND part NOT GLOB '*[^a-z0-9-]*' AND part NOT GLOB '*-' AND part NOT GLOB '*--*'),
    purpose TEXT CONSTRAINT audit_events_purpose_check CHECK (length(purpose) <= 32 AND instr(purpose, char(0)) = 0 AND purpose GLOB '[a-z0-9]*' AND purpose NOT GLOB '*[^a-z0-9-]*' AND purpose NOT GLOB '*-' AND purpose NOT GLOB '*--*'),
    launch_id TEXT CONSTRAINT audit_events_launch_id_check CHECK (length(launch_id) = 39 AND launch_id GLOB 'agent_launch_[0-7]*' AND substr(launch_id, 14) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'), -- null: the grant is for no launch
    worker_id TEXT CONSTRAINT audit_events_worker_id_check CHECK (length(worker_id) = 33 AND worker_id GLOB 'worker_[0-7]*' AND substr(worker_id, 8) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    worker_token_id TEXT CONSTRAINT audit_events_worker_token_id_check CHECK (length(worker_token_id) = 39 AND worker_token_id GLOB 'worker_token_[0-7]*' AND substr(worker_token_id, 14) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    name TEXT CONSTRAINT audit_events_name_check CHECK (length(name) <= 63 AND instr(name, char(0)) = 0 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    address TEXT CONSTRAINT audit_events_address_check CHECK (length(address) BETWEEN 2 AND 45 AND instr(address, char(0)) = 0 AND address NOT GLOB '*[^0-9a-f.:]*'),
    key_sha256 TEXT CONSTRAINT audit_events_key_sha256_check CHECK (length(key_sha256) = 64 AND instr(key_sha256, char(0)) = 0 AND key_sha256 NOT GLOB '*[^0-9a-f]*'),
    serial TEXT CONSTRAINT audit_events_serial_check CHECK (length(serial) BETWEEN 1 AND 40 AND instr(serial, char(0)) = 0 AND serial NOT GLOB '*[^0-9a-f]*'),
    rule TEXT CONSTRAINT audit_events_rule_check CHECK (length(rule) <= 40 AND instr(rule, char(0)) = 0 AND rule GLOB '[a-z]*' AND rule NOT GLOB '*[^a-z0-9-]*'), -- null: nothing was refused
    count INTEGER CONSTRAINT audit_events_count_check CHECK (count >= 1),
    CONSTRAINT audit_events_grant_check CHECK (
        (grant_id IS NULL) = (part IS NULL) AND (grant_id IS NULL) = (purpose IS NULL)
        AND (launch_id IS NULL OR grant_id IS NOT NULL)),
    CONSTRAINT audit_events_secret_check CHECK (
        (secret_id IS NULL) = (version IS NULL)
        AND (secret_id IS NOT NULL OR action NOT GLOB 'secrets.*')),
    CONSTRAINT audit_events_refusal_check CHECK (count IS NULL OR rule IS NOT NULL)
) STRICT;

INSERT INTO audit_events_next
    (sequence, created_at, action, kind, secret_id, version, actor, grant_id, part, purpose, launch_id)
SELECT sequence, created_at, action, kind, secret_id, version, actor, grant_id, part, purpose, launch_id
FROM audit_events;

-- Its indexes and triggers go with it. No trigger fires for a dropped table.
DROP TABLE audit_events;
ALTER TABLE audit_events_next RENAME TO audit_events;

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
