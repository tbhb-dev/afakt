-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- A worker numbers its claims and stops in one sequence, control_no.
-- not_polling_since is when the server last found that the worker takes no work
-- from its task queue.
CREATE TABLE workers (
    id uuid CONSTRAINT workers_pkey PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL CONSTRAINT workers_revision_check CHECK (revision >= 1),
    name text NOT NULL CONSTRAINT workers_name_check CHECK (name ~ '^[a-z][a-z0-9-]{0,62}$'),
    is_unschedulable boolean NOT NULL,
    user_labels jsonb NOT NULL CONSTRAINT workers_user_labels_check CHECK (jsonb_typeof(user_labels) = 'object'),
    os text NOT NULL CONSTRAINT workers_os_check CHECK (length(os) BETWEEN 1 AND 63),
    architecture text NOT NULL CONSTRAINT workers_architecture_check CHECK (length(architecture) BETWEEN 1 AND 63),
    hypervisor text NOT NULL CONSTRAINT workers_hypervisor_check CHECK (length(hypervisor) BETWEEN 0 AND 63),
    version text NOT NULL CONSTRAINT workers_version_check CHECK (length(version) BETWEEN 1 AND 128),
    capacity_cpus bigint NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_cpus_check CHECK (capacity_cpus >= 0),
    capacity_memory_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_memory_bytes_check CHECK (capacity_memory_bytes >= 0),
    capacity_workloads bigint NOT NULL DEFAULT 0 CONSTRAINT workers_capacity_workloads_check CHECK (capacity_workloads >= 0),
    allocatable_cpus bigint NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_cpus_check CHECK (allocatable_cpus >= 0),
    allocatable_memory_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_memory_bytes_check CHECK (allocatable_memory_bytes >= 0),
    allocatable_workloads bigint NOT NULL DEFAULT 0 CONSTRAINT workers_allocatable_workloads_check CHECK (allocatable_workloads >= 0),
    overhead_memory_bytes bigint NOT NULL DEFAULT 0 CONSTRAINT workers_overhead_memory_bytes_check CHECK (overhead_memory_bytes >= 0),
    worker_not_ready_reason text NOT NULL CONSTRAINT workers_worker_not_ready_reason_check CHECK (length(worker_not_ready_reason) <= 128),
    reported_at timestamptz NOT NULL,
    report_run bigint NOT NULL DEFAULT 0 CONSTRAINT workers_report_run_check CHECK (report_run >= 0),
    report_sequence bigint NOT NULL DEFAULT 0 CONSTRAINT workers_report_sequence_check CHECK (report_sequence >= 0),
    removed_at timestamptz,
    control_no bigint NOT NULL DEFAULT 0
        CONSTRAINT workers_control_no_check CHECK (control_no >= 0),
    not_polling_since timestamptz
);

CREATE UNIQUE INDEX workers_name_key ON workers (name) WHERE removed_at IS NULL;
