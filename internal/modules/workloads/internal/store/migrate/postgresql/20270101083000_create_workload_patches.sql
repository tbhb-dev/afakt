-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
CREATE TABLE workload_patches (
    instance_id uuid NOT NULL CONSTRAINT workload_patches_pkey PRIMARY KEY
        CONSTRAINT workload_patches_instance_id_fkey REFERENCES workload_instances (id),
    content_id uuid NOT NULL CONSTRAINT workload_patches_content_id_fkey REFERENCES workload_content (id),
    size bigint NOT NULL CONSTRAINT workload_patches_size_check CHECK (size BETWEEN 0 AND 8388608),
    digest text NOT NULL CONSTRAINT workload_patches_digest_check CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT workload_patches_content_id_key UNIQUE (content_id)
);
