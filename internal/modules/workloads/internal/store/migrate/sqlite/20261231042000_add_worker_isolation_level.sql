-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- Empty for a worker whose isolation is what afakt gives by default.
ALTER TABLE workers ADD COLUMN isolation_level TEXT NOT NULL DEFAULT ''
    CONSTRAINT workers_isolation_level_check CHECK (length(isolation_level) <= 63);
