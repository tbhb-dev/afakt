-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of a sign-in token of af has the token's ID and end. Neither column has room
-- for the token.
ALTER TABLE audit_events ADD COLUMN af_token_id TEXT CONSTRAINT audit_events_af_token_id_check CHECK (length(af_token_id) = 35 AND af_token_id GLOB 'af_token_[0-7]*' AND substr(af_token_id, 10) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*');
ALTER TABLE audit_events ADD COLUMN expires_at TEXT CONSTRAINT audit_events_expires_at_check CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z');
