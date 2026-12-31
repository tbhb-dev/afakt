-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The record of a token for a workload's instance has the instance and the
-- token's jti. Each column has room for an ID only, and none for the token.
ALTER TABLE audit_events ADD COLUMN workload_instance_id TEXT CONSTRAINT audit_events_workload_instance_id_check CHECK (length(workload_instance_id) = 44 AND workload_instance_id GLOB 'workload_instance_[0-7]*' AND substr(workload_instance_id, 19) NOT GLOB '*[^0-9a-hjkmnp-tv-z]*');
ALTER TABLE audit_events ADD COLUMN token_jti TEXT CONSTRAINT audit_events_token_jti_check CHECK (length(token_jti) = 26 AND instr(token_jti, char(0)) = 0 AND token_jti GLOB '[0-7]*' AND token_jti NOT GLOB '*[^0-9a-hjkmnp-tv-z]*');
