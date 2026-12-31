-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- Revision 1 of each project that's already there, with its one event. Besides
-- this file, only records.recordChange writes to either table.

-- The subject and the event have the public ID, which is the UUID's 128 bits
-- after two zero bits, in 26 Crockford digits.
WITH found AS (
    SELECT p.id, p.name, p.created_at, uuidv7() AS message_id,
        'project_' || (
            SELECT string_agg(substr('0123456789abcdefghjkmnpqrstvwxyz',
                substring(B'00' || ('x' || replace(p.id::text, '-', ''))::bit(128) FROM digit * 5 + 1 FOR 5)::bit(5)::int + 1, 1),
                '' ORDER BY digit)
            FROM generate_series(0, 25) AS digit
        ) AS public_id
    FROM projects AS p
), revisions AS (
    INSERT INTO record_revisions (project_id, record_kind, record_id, revision, actor_kind, happened_at, changed_fields)
    SELECT id, 'project', id, 1, 'server', created_at, jsonb_build_object('name', name) FROM found
)
INSERT INTO outbox_messages (id, subject, event_document)
SELECT message_id, 'afakt.events.' || public_id || '.project.' || public_id,
    jsonb_build_object(
        'specversion', '1.0', 'id', message_id, 'source', 'urn:afakt:server',
        'type', 'dev.afakt.project.changed',
        'time', to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
        'afaktproject', public_id,
        'data', jsonb_build_object('kind', 'project', 'id', public_id, 'revision', 1))
FROM found;
