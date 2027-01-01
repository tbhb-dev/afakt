-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- message explains why a launch failed, in afakt's own words, when reason alone
-- isn't enough. It's null when there's nothing more to say.
ALTER TABLE agent_launches ADD COLUMN message text;
