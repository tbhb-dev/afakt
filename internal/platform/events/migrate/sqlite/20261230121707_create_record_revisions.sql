-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- One row for each revision of a record. record_id and actor_id have no foreign
-- key, because each can name a row of more than one table. project_id has none,
-- because the projects are a module's. Without a rowid, no INSERT OR REPLACE can
-- put a row in the place of another through it.
CREATE TABLE record_revisions (
    id TEXT NOT NULL CONSTRAINT record_revisions_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    project_id TEXT, -- null: a record of the server
    record_kind TEXT NOT NULL CONSTRAINT record_revisions_record_kind_check CHECK (length(record_kind) <= 63 AND instr(record_kind, char(0)) = 0 AND record_kind GLOB '[a-z]*' AND record_kind NOT GLOB '*[^a-z-]*' AND record_kind NOT LIKE '%-' AND record_kind NOT LIKE '%--%'),
    record_id TEXT NOT NULL,
    revision INTEGER NOT NULL CONSTRAINT record_revisions_revision_check CHECK (revision >= 1),
    actor_kind TEXT NOT NULL CONSTRAINT record_revisions_actor_kind_check CHECK (actor_kind IN ('operator', 'server', 'agent', 'account')),
    actor_id TEXT, -- null for the operator and the server
    happened_at TEXT NOT NULL,
    reason TEXT CONSTRAINT record_revisions_reason_check CHECK (length(reason) BETWEEN 1 AND 1024), -- null: nobody gave one
    changed_fields TEXT NOT NULL CONSTRAINT record_revisions_changed_fields_check CHECK (json_valid(changed_fields) AND json_type(changed_fields) = 'object'),
    source_url TEXT CONSTRAINT record_revisions_source_url_check CHECK (length(source_url) BETWEEN 1 AND 2048), -- null: it began in afakt
    CONSTRAINT record_revisions_actor_kind_actor_id_check CHECK ((actor_kind IN ('agent', 'account')) = (actor_id IS NOT NULL)),
    CONSTRAINT record_revisions_revision_source_url_check CHECK (revision = 1 OR source_url IS NULL),
    CONSTRAINT record_revisions_record_id_revision_key UNIQUE (record_id, revision)
) WITHOUT ROWID;
CREATE INDEX record_revisions_project_id_idx ON record_revisions (project_id);

-- +goose StatementBegin
CREATE TRIGGER record_revisions_update BEFORE UPDATE ON record_revisions
BEGIN SELECT RAISE(ABORT, 'record_revisions is append-only'); END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER record_revisions_delete BEFORE DELETE ON record_revisions
BEGIN SELECT RAISE(ABORT, 'record_revisions is append-only'); END;
-- +goose StatementEnd
-- +goose StatementBegin
-- INSERT OR REPLACE would otherwise delete without the delete trigger.
CREATE TRIGGER record_revisions_replace BEFORE INSERT ON record_revisions
WHEN EXISTS (SELECT 1 FROM record_revisions
    WHERE id = NEW.id OR (record_id = NEW.record_id AND revision = NEW.revision))
BEGIN SELECT RAISE(ABORT, 'record_revisions is append-only'); END;
-- +goose StatementEnd
