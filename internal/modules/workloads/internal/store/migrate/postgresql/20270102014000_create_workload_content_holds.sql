-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
CREATE TABLE workload_content_holds (
    content_id uuid NOT NULL CONSTRAINT workload_content_holds_content_id_fkey REFERENCES workload_content (id),
    owner text NOT NULL CONSTRAINT workload_content_holds_owner_check CHECK (length(owner) BETWEEN 1 AND 255),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workload_content_holds_pkey PRIMARY KEY (content_id, owner)
);
