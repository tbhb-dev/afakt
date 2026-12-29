// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workers registers workers and refreshes their reports.
package workers

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Records saves a complete report in one transaction.
type Records interface {
	SaveWorkerReport(ctx context.Context, report worker.Report) error
}

// Service takes reports on the server that holds the database lock.
type Service struct{ Records Records }

// Report answers as soon as the save ends.
func (s Service) Report(ctx context.Context, report worker.Report) error {
	return s.Records.SaveWorkerReport(ctx, report)
}
