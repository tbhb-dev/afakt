// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import _ "embed"

//go:embed migrations/001_events.sql
var createEvents string

//go:embed migrations/002_agent.sql
var createAgent string

//go:embed migrations/0003_workspaces.up.sql
var createWorkspaces string

//go:embed migrations/0004_workloads.up.sql
var createWorkloads string

//go:embed migrations/0005_projects.up.sql
var createProjects string

//go:embed migrations/0006_workers.up.sql
var createWorkers string

//go:embed migrations/0007_workload_execs.up.sql
var createWorkloadExecs string

//go:embed migrations/0008_outbox_messages.up.sql
var createOutboxMessages string

//go:embed migrations/0009_idempotency_keys.up.sql
var createIdempotencyKeys string

//go:embed migrations/0010_project_foreign_keys.up.sql
var addProjectForeignKeys string
