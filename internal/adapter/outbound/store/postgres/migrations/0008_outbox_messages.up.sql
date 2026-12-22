-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS outbox_messages (
    id uuid DEFAULT uuidv7() CONSTRAINT outbox_messages_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    subject text NOT NULL,
    event_document jsonb NOT NULL CONSTRAINT outbox_messages_event_document_check CHECK (jsonb_typeof(event_document) = 'object'),
    published_at timestamptz,
    CONSTRAINT outbox_messages_subject_check CHECK (length(subject) <= 255 AND subject ~ '^afakt[.]events([.][a-z0-9_-]+){3}$'),
    CONSTRAINT outbox_messages_event_document_size_check CHECK (octet_length(event_document::text) <= 8192)
);

CREATE INDEX IF NOT EXISTS outbox_messages_pending_idx ON outbox_messages (id) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS outbox_messages_published_at_idx ON outbox_messages (published_at);
