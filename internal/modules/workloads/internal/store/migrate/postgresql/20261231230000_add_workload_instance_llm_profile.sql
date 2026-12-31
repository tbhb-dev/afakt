-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- llm_profile is the profile for model requests that the workload's spec named
-- when the instance began, as PROVIDER:NAME, and null without one. It never
-- changes, so an instance keeps its model account whatever the spec says later.
ALTER TABLE workload_instances ADD COLUMN llm_profile text;
