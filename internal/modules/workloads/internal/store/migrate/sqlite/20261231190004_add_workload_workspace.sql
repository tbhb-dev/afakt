-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- What the workspace of a workload from a repository started with: the commit, and
-- the branch if it isn't a detached HEAD.
ALTER TABLE workloads ADD COLUMN workspace_commit TEXT
    CONSTRAINT workloads_workspace_commit_check CHECK (length(workspace_commit) IN (40, 64) AND workspace_commit NOT GLOB '*[^0-9a-f]*');
ALTER TABLE workloads ADD COLUMN workspace_branch TEXT
    CONSTRAINT workloads_workspace_branch_check CHECK (length(workspace_branch) BETWEEN 1 AND 255 AND instr(workspace_branch, char(0)) = 0);
