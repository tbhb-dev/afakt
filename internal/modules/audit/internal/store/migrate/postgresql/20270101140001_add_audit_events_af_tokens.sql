-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of a sign-in token of af has the token's ID and end. Neither column has room
-- for the token.
ALTER TABLE audit_events
    ADD COLUMN af_token_id uuid,
    ADD COLUMN expires_at timestamptz;
