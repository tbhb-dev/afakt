-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- Empty for a worker whose isolation is what afakt gives by default.
ALTER TABLE workers ADD COLUMN isolation_level text NOT NULL DEFAULT ''
    CONSTRAINT workers_isolation_level_check CHECK (length(isolation_level) <= 63);
-- The level of the worker that claimed the instance, as it was then. Before the
-- claim, it's the one of the reservation's worker, or NULL without one.
ALTER TABLE workload_instances ADD COLUMN isolation_level text
    CONSTRAINT workload_instances_isolation_level_check CHECK (length(isolation_level) <= 63);
