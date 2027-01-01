-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE audit_events
    ADD COLUMN af_kind text,
    ADD COLUMN proof text,
    ADD COLUMN route text;
