// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

import (
	"context"
	"time"
)

// Record is what a module logs. It never holds the value of a secret. Fields that don't
// belong to the action are empty.
type Record struct {
	Action   Action
	SecretID string
	Version  uint64
	Actor    string // Who asked for a change.

	// A grant.
	GrantID, Part, Purpose, LaunchID string
}

// Entry is a record as the log gives it back, with the time of writing.
type Entry struct {
	Record

	At time.Time
}

// Writer stores records. A store of the log implements it.
type Writer interface {
	// Write returns once the record is durable, or writes it in the transaction that ctx
	// carries, and then the record lasts if that transaction commits. It refuses a record
	// of a Change action when ctx carries no transaction, so that a wrong context can't
	// split a change from its record. The other kinds are written without a transaction.
	Write(ctx context.Context, r Record) error
}

// Reader answers questions about the log.
type Reader interface {
	// Has reports whether the log has a record of the action for the secret.
	Has(ctx context.Context, action Action, secretID string) (bool, error)
}
