-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE audit_events ADD COLUMN af_kind TEXT;
ALTER TABLE audit_events ADD COLUMN proof TEXT;
ALTER TABLE audit_events ADD COLUMN route TEXT;
