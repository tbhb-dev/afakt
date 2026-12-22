-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS outbox_messages (
    id TEXT NOT NULL CONSTRAINT outbox_messages_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    subject TEXT NOT NULL,
    event_document TEXT NOT NULL CONSTRAINT outbox_messages_event_document_check CHECK (json_valid(event_document) AND json_type(event_document) = 'object'),
    published_at TEXT,
    CONSTRAINT outbox_messages_subject_check CHECK (length(subject) <= 255 AND subject GLOB 'afakt.events.*.*.*'
        AND length(subject) - length(replace(subject, '.', '')) = 4
        AND subject NOT GLOB '*[^a-z0-9_.-]*' AND subject NOT LIKE '%..%' AND subject NOT LIKE '%.'),
    CONSTRAINT outbox_messages_event_document_size_check CHECK (length(CAST(event_document AS BLOB)) <= 8192)
);

CREATE INDEX IF NOT EXISTS outbox_messages_pending_idx ON outbox_messages (id) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_messages_published_at_idx ON outbox_messages (published_at);
