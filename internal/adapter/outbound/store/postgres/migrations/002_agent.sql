-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS agent_records (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    project TEXT NOT NULL,
    body TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS outbox (
    seq BIGSERIAL PRIMARY KEY,
    record_id TEXT NOT NULL REFERENCES agent_records(id),
    kind TEXT NOT NULL,
    project TEXT NOT NULL,
    body TEXT NOT NULL
);
