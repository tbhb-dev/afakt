-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of the end of a sign-in of af has the sign-in's ID and its computer's name.
-- Still no column has room for a token: the name has at most 63 bytes, without uppercase
-- letters or underscores.
ALTER TABLE audit_events ADD COLUMN af_sign_in_id TEXT CONSTRAINT audit_events_af_sign_in_id_check CHECK (length(af_sign_in_id) = 36 AND instr(af_sign_in_id, char(0)) = 0 AND af_sign_in_id NOT GLOB '*[^0-9a-f-]*');
ALTER TABLE audit_events ADD COLUMN computer_name TEXT CONSTRAINT audit_events_computer_name_check CHECK (length(computer_name) BETWEEN 1 AND 63 AND instr(computer_name, char(0)) = 0 AND computer_name NOT GLOB '*[^a-z0-9.-]*');
