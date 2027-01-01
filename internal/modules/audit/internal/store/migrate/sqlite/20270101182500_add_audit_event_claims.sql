-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
ALTER TABLE audit_events ADD COLUMN claims TEXT NOT NULL DEFAULT 'null';
