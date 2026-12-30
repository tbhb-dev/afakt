-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- A worker numbers its claims and stops in one sequence, control_no.
-- not_polling_since is when the server last found that the worker takes no work
-- from its task queue.
CREATE TABLE workers (
    id TEXT NOT NULL CONSTRAINT workers_pkey PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')),
    revision INTEGER NOT NULL CONSTRAINT workers_revision_check CHECK (revision >= 1),
    name TEXT NOT NULL CONSTRAINT workers_name_check CHECK (length(name) <= 63 AND instr(name, char(0)) = 0 AND name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9-]*'),
    is_unschedulable INTEGER NOT NULL CONSTRAINT workers_is_unschedulable_check CHECK (is_unschedulable IN (0, 1)),
    user_labels TEXT NOT NULL CONSTRAINT workers_user_labels_check CHECK (json_valid(user_labels) AND json_type(user_labels) = 'object'),
    os TEXT NOT NULL CONSTRAINT workers_os_check CHECK (length(os) BETWEEN 1 AND 63),
    architecture TEXT NOT NULL CONSTRAINT workers_architecture_check CHECK (length(architecture) BETWEEN 1 AND 63),
    hypervisor TEXT NOT NULL CONSTRAINT workers_hypervisor_check CHECK (length(hypervisor) BETWEEN 0 AND 63),
    version TEXT NOT NULL CONSTRAINT workers_version_check CHECK (length(version) BETWEEN 1 AND 128),
    capacity_cpus INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_cpus_check CHECK (capacity_cpus >= 0),
    capacity_memory_bytes INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_memory_bytes_check CHECK (capacity_memory_bytes >= 0),
    capacity_workloads INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_workloads_check CHECK (capacity_workloads >= 0),
    allocatable_cpus INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_cpus_check CHECK (allocatable_cpus >= 0),
    allocatable_memory_bytes INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_memory_bytes_check CHECK (allocatable_memory_bytes >= 0),
    allocatable_workloads INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_workloads_check CHECK (allocatable_workloads >= 0),
    overhead_memory_bytes INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_overhead_memory_bytes_check CHECK (overhead_memory_bytes >= 0),
    worker_not_ready_reason TEXT NOT NULL CONSTRAINT workers_worker_not_ready_reason_check CHECK (length(worker_not_ready_reason) <= 128),
    reported_at TEXT NOT NULL,
    report_run INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_report_run_check CHECK (report_run >= 0),
    report_sequence INTEGER NOT NULL DEFAULT 0 CONSTRAINT workers_report_sequence_check CHECK (report_sequence >= 0),
    removed_at TEXT,
    control_no INTEGER NOT NULL DEFAULT 0
        CONSTRAINT workers_control_no_check CHECK (control_no >= 0),
    not_polling_since TEXT
);

CREATE UNIQUE INDEX workers_name_key ON workers (name) WHERE removed_at IS NULL;
