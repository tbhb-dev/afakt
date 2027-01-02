-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
CREATE TABLE workload_patches (
    instance_id TEXT NOT NULL CONSTRAINT workload_patches_pkey PRIMARY KEY
        CONSTRAINT workload_patches_instance_id_fkey REFERENCES workload_instances (id),
    content_id TEXT NOT NULL CONSTRAINT workload_patches_content_id_fkey REFERENCES workload_content (id),
    size INTEGER NOT NULL CONSTRAINT workload_patches_size_check CHECK (size BETWEEN 0 AND 8388608),
    digest TEXT NOT NULL CONSTRAINT workload_patches_digest_check CHECK (length(digest) = 71 AND digest GLOB 'sha256:*' AND substr(digest, 8) NOT GLOB '*[^0-9a-f]*'),
    CONSTRAINT workload_patches_content_id_key UNIQUE (content_id)
);
