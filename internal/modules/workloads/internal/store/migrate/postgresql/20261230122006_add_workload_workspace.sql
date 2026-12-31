-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- What the workspace of a workload from a repository started with: the commit, and
-- the branch if it isn't a detached HEAD.
ALTER TABLE workloads
    ADD COLUMN workspace_commit text CONSTRAINT workloads_workspace_commit_check
        CHECK (workspace_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    ADD COLUMN workspace_branch text CONSTRAINT workloads_workspace_branch_check
        CHECK (length(workspace_branch) BETWEEN 1 AND 255);
