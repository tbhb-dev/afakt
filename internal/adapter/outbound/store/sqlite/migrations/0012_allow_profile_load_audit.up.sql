-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- A profile-load grant belongs to no launch. SQLite can't change a CHECK, so this
-- copies the entries into a new table with the indexes and triggers of the old one.
CREATE TABLE secret_audit_events_next (
    sequence INTEGER NOT NULL CONSTRAINT secret_audit_events_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now'))
        CONSTRAINT secret_audit_events_created_at_check CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
    event TEXT NOT NULL CONSTRAINT secret_audit_events_event_check CHECK (event IN ('created', 'granted')),
    secret_id TEXT NOT NULL CONSTRAINT secret_audit_events_secret_id_check CHECK (length(secret_id) = 33 AND secret_id GLOB 'secret_[0-7]*' AND substr(secret_id, 8) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    version INTEGER NOT NULL CONSTRAINT secret_audit_events_version_check CHECK (version >= 1),
    actor TEXT CONSTRAINT secret_audit_events_actor_check CHECK (length(actor) BETWEEN 1 AND 32),
    grant_id TEXT CONSTRAINT secret_audit_events_grant_id_check CHECK (length(grant_id) = 32 AND grant_id GLOB 'grant_[0-7]*' AND substr(grant_id, 7) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    part TEXT CONSTRAINT secret_audit_events_part_check CHECK (part IN ('llm-gateway')),
    purpose TEXT CONSTRAINT secret_audit_events_purpose_check CHECK (purpose IN ('model-requests', 'profile-load')),
    launch_id TEXT CONSTRAINT secret_audit_events_launch_id_check CHECK (length(launch_id) = 39 AND launch_id GLOB 'agent_launch_[0-7]*' AND substr(launch_id, 14) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*'),
    CONSTRAINT secret_audit_events_event_actor_check CHECK ((event = 'created') = (actor IS NOT NULL)),
    CONSTRAINT secret_audit_events_event_grant_check CHECK (
        (event = 'granted') = (grant_id IS NOT NULL) AND (event = 'granted') = (part IS NOT NULL)
        AND (event = 'granted') = (purpose IS NOT NULL)
        -- Without IS NOT NULL, this is NULL for an entry without a purpose, which a
        -- CHECK passes, so that such an entry could name a launch.
        AND (purpose IS NOT NULL AND purpose = 'model-requests') = (launch_id IS NOT NULL))
) STRICT;

INSERT INTO secret_audit_events_next
(sequence, created_at, event, secret_id, version, actor, grant_id, part, purpose, launch_id)
SELECT sequence, created_at, event, secret_id, version, actor, grant_id, part, purpose, launch_id
FROM secret_audit_events;

DROP TABLE secret_audit_events;
ALTER TABLE secret_audit_events_next RENAME TO secret_audit_events;

CREATE INDEX secret_audit_events_secret_id_sequence_idx ON secret_audit_events (secret_id, sequence);
CREATE INDEX secret_audit_events_created_at_idx ON secret_audit_events (created_at);

CREATE TRIGGER secret_audit_events_update BEFORE UPDATE ON secret_audit_events
BEGIN SELECT RAISE(ABORT, 'secret_audit_events is append-only'); END;
CREATE TRIGGER secret_audit_events_delete BEFORE DELETE ON secret_audit_events
BEGIN SELECT RAISE(ABORT, 'secret_audit_events is append-only'); END;
-- INSERT OR REPLACE would otherwise delete without the delete trigger.
CREATE TRIGGER secret_audit_events_replace BEFORE INSERT ON secret_audit_events
WHEN EXISTS (SELECT 1 FROM secret_audit_events WHERE sequence = NEW.sequence)
BEGIN SELECT RAISE(ABORT, 'secret_audit_events is append-only'); END;
