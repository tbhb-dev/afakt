-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- deletion_worker_id is the worker that has yet to say that it has removed the
-- workload's files, and deletion_control_no that deletion's number among the
-- worker's instructions. Both are NULL while no deletion is out. files_left_path
-- and files_left_reason are what the last deletion couldn't remove, and NULL
-- without that.
ALTER TABLE workloads ADD COLUMN deletion_worker_id TEXT
    CONSTRAINT workloads_deletion_worker_id_fkey REFERENCES workers (id);
ALTER TABLE workloads ADD COLUMN deletion_control_no INTEGER
    CONSTRAINT workloads_deletion_control_no_check CHECK (deletion_control_no >= 1);
ALTER TABLE workloads ADD COLUMN files_left_path TEXT
    CONSTRAINT workloads_files_left_path_check CHECK (length(files_left_path) BETWEEN 1 AND 4096 AND instr(files_left_path, char(0)) = 0);
ALTER TABLE workloads ADD COLUMN files_left_reason TEXT
    CONSTRAINT workloads_files_left_reason_check CHECK (length(files_left_reason) <= 1024 AND instr(files_left_reason, char(0)) = 0);

CREATE INDEX workloads_deletion_worker_id_idx ON workloads (deletion_worker_id);
