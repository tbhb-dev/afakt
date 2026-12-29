-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Revision 1 of each project that's already there, with its one event. Besides
-- this file, only records.recordChange writes to either table.

-- afakt creates no project but the default one, so far. Another one takes its
-- revision's ID from its own.
INSERT INTO record_revisions (id, project_id, record_kind, record_id, revision, actor_kind, happened_at, changed_fields)
SELECT CASE id WHEN 'project_01kc000000e008000000000001' THEN 'record_revision_01kc000000e008000000000002'
        ELSE 'record_revision_' || substr(id, 9) END,
    id, 'project', id, 1, 'server', created_at, json_object('name', name)
FROM projects;

-- The message's ID is a UUIDv7. MATERIALIZED gives the row and its event the same one.
WITH found AS MATERIALIZED (
    SELECT id, created_at,
        lower(printf('%08x-%04x-7%s-8%s-%s',
            CAST(unixepoch('subsec') * 1000 AS INTEGER) >> 16, CAST(unixepoch('subsec') * 1000 AS INTEGER) & 65535,
            substr(hex(randomblob(2)), 2), substr(hex(randomblob(2)), 2), hex(randomblob(6)))) AS message_id
    FROM projects
)
INSERT INTO outbox_messages (id, subject, event_document)
SELECT message_id, 'afakt.events.' || id || '.project.' || id,
    json_object(
        'specversion', '1.0', 'id', message_id, 'source', 'urn:afakt:server',
        'type', 'dev.afakt.project.changed', 'time', created_at, 'afaktproject', id,
        'data', json_object('kind', 'project', 'id', id, 'revision', 1))
FROM found;
