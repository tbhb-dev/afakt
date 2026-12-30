// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package audittest has a logger for the tests of modules that log.
package audittest

import (
	"context"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/audit"
)

// Logger is an audit.Logger that keeps what it gets. It takes a record of any action.
// Its zero value is ready, and it's safe for more than one goroutine.
type Logger struct {
	// Err is what Log returns. A test sets it to make the logger fail.
	Err error

	mutex   sync.Mutex
	records []audit.Record
}

var _ audit.Logger = (*Logger)(nil)

// Log keeps the record, also one that it then fails on, and returns Err.
func (l *Logger) Log(_ context.Context, r audit.Record) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.records = append(l.records, r)

	return l.Err
}

// Records returns what the logger got, the oldest first.
func (l *Logger) Records() []audit.Record {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return slices.Clone(l.records)
}
