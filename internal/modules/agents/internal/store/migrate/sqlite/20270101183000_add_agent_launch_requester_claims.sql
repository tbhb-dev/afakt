-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE agent_launches ADD COLUMN requester TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_launches ADD COLUMN requester_claims TEXT NOT NULL DEFAULT 'null';
