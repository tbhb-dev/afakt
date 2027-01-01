-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- The size and digest of the launch's workspace patch, which the content store of
-- workloads has. Both are null without a whole patch. An empty patch has the size 0.
ALTER TABLE agent_launches
    ADD COLUMN patch_size bigint
        CONSTRAINT agent_launches_patch_size_check CHECK (patch_size >= 0),
    ADD COLUMN patch_digest text
        CONSTRAINT agent_launches_patch_digest_check CHECK (patch_digest ~ '^sha256:[0-9a-f]{64}$'),
    ADD CONSTRAINT agent_launches_patch_check CHECK ((patch_size IS NULL) = (patch_digest IS NULL));
