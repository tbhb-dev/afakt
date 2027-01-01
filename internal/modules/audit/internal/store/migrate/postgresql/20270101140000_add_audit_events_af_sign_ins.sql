-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of the end of a sign-in of af has the sign-in's ID and its computer's name.
-- Still no column has room for a token: the name has at most 63 bytes, without uppercase
-- letters or underscores.
ALTER TABLE audit_events
    ADD COLUMN af_sign_in_id uuid,
    ADD COLUMN computer_name text CONSTRAINT audit_events_computer_name_check CHECK (computer_name ~ '^[a-z0-9.-]{1,63}$');
