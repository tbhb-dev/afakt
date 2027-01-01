-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- Why the worker couldn't store the instance's workspace patch, as its end report
-- says, and null without such a report or with a stored patch.
ALTER TABLE workload_instances ADD COLUMN patch_failure TEXT
    CONSTRAINT workload_instances_patch_failure_check
    CHECK (patch_failure IN ('patch-too-large', 'patch-missing'));
