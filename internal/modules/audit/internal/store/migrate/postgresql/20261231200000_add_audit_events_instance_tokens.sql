-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of a token for a workload's instance has the instance and the
-- token's jti. Each column has room for an ID only, and none for the token.
ALTER TABLE audit_events
    ADD COLUMN workload_instance_id uuid,
    ADD COLUMN token_jti text CONSTRAINT audit_events_token_jti_check CHECK (token_jti ~ '^[0-7][0-9a-hjkmnp-tv-z]{25}$');
