// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package projects implements the SQL of projects and of what belongs to them,
// with the history and the event of each change.
package projects

import "go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"

// Store reads and writes projects in a migrated database, which its caller
// closes.
type Store struct{ database dialect.Database }

// New makes a store on the database.
func New(database dialect.Database) Store { return Store{database: database} }
