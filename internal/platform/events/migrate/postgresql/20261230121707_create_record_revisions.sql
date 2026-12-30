-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- One row for each revision of a record. record_id and actor_id have no foreign
-- key, because each can name a row of more than one table. project_id has none,
-- because the projects are a module's.
CREATE TABLE record_revisions (
    id uuid DEFAULT uuidv7() CONSTRAINT record_revisions_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    project_id uuid, -- null: a record of the server
    record_kind text NOT NULL CONSTRAINT record_revisions_record_kind_check CHECK (length(record_kind) <= 63 AND record_kind ~ '^[a-z]+(-[a-z]+)*$'),
    record_id uuid NOT NULL,
    revision bigint NOT NULL CONSTRAINT record_revisions_revision_check CHECK (revision >= 1),
    actor_kind text NOT NULL CONSTRAINT record_revisions_actor_kind_check CHECK (actor_kind IN ('operator', 'server', 'agent', 'account')),
    actor_id uuid, -- null for the operator and the server
    happened_at timestamptz NOT NULL,
    reason text CONSTRAINT record_revisions_reason_check CHECK (length(reason) BETWEEN 1 AND 1024), -- null: nobody gave one
    changed_fields jsonb NOT NULL CONSTRAINT record_revisions_changed_fields_check CHECK (jsonb_typeof(changed_fields) = 'object'),
    source_url text CONSTRAINT record_revisions_source_url_check CHECK (length(source_url) BETWEEN 1 AND 2048), -- null: it began in afakt
    CONSTRAINT record_revisions_actor_kind_actor_id_check CHECK ((actor_kind IN ('agent', 'account')) = (actor_id IS NOT NULL)),
    CONSTRAINT record_revisions_revision_source_url_check CHECK (revision = 1 OR source_url IS NULL),
    CONSTRAINT record_revisions_record_id_revision_key UNIQUE (record_id, revision)
);
CREATE INDEX record_revisions_project_id_idx ON record_revisions (project_id);

-- +goose StatementBegin
CREATE FUNCTION refuse_record_revision_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'record_revisions is append-only';
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER record_revisions_append_only BEFORE UPDATE OR DELETE OR TRUNCATE
    ON record_revisions FOR EACH STATEMENT EXECUTE FUNCTION refuse_record_revision_change();
-- +goose StatementEnd
