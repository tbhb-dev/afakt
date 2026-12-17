-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

CREATE TABLE IF NOT EXISTS events (
    seq BIGINT PRIMARY KEY,
    body TEXT NOT NULL
);
