// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import "testing"

// postgresDriver is the name of PostgreSQL's driver in database/sql.
const postgresDriver = "pgx"

// Contract runs every check of the store on one new database.
func Contract(t *testing.T, fresh Database) {
	t.Helper()

	postgres := fresh.Driver == postgresDriver
	columns := SQLiteWorkerColumns

	path := fresh.Path

	if postgres {
		columns = PostgresWorkerColumns
	}

	WorkerReports(t, fresh.Open(t), fresh.Open(t), fresh.Driver, path)

	// SQLite checks foreign keys only on a connection that asks for it.
	if !postgres {
		path += "&_pragma=foreign_keys(1)"
	}

	store := fresh.Open(t)
	database := OpenSQL(t, fresh.Driver, path)

	WorkerList(t, store, database)
	WorkerRemoval(t, store, fresh.Open(t), database)
	WorkerRemovalOrders(t, store, database)
	WorkerChanges(t, store, fresh.Open(t), database)
	Workers(t, database, columns)
	Workloads(t, store, database, postgres)
	InstanceStatus(t, store, database, postgres)
	Content(t, store, database, postgres)
	Outputs(t, store, database, postgres)
	OutputParts(t, store, database, postgres)
	Patches(t, store, database, postgres)
	Lifecycle(t, store, database, postgres)
	Claims(t, store, fresh.Open(t), database, postgres)
	Numbering(t, store, fresh.Open(t), database, postgres)
	Vouching(t, store, fresh.Open(t), database, postgres)
	Deployment(t, store, fresh.Open(t))
	BlockedReport(t, fresh.Open(t), fresh.Driver, fresh.Path)
}

// Deployment checks that each server on a database reads the same ID of it.
func Deployment(t *testing.T, first, second *Server) {
	t.Helper()

	one, err := first.DeploymentID(t.Context())
	must(t, err)

	two, err := second.DeploymentID(t.Context())
	must(t, err)

	if one == "" || one != two {
		t.Errorf("got the deployments %q and %q", one, two)
	}
}
