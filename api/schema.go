// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package api has the files of the API's schemas, so that a server can check a
// request against them.
package api

import "embed"

// Schemas has the schemas of the groups that a server checks requests of, at
// paths such as worker/v1/schemas/WorkerReport.yaml.
//
//go:embed af/v1/schemas agents/v1/schemas common/v1/schemas worker/v1/schemas workers/v1/schemas workload/v1/schemas workloads/v1/schemas
var Schemas embed.FS

// WorkerRoutes has the files that list each route of the worker API, so that a test
// can call every one of them.
//
//go:embed worker/v1/index.yaml worker/v1/paths
var WorkerRoutes embed.FS
