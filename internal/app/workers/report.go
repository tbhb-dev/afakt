// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workers registers workers and refreshes their reports.
package workers

import (
	"context"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Records saves a complete report in one transaction.
type Records interface {
	SaveWorkerReport(ctx context.Context, report worker.Report) error
}

// Starts is the database's side of the starts that workers have claimed. Each
// call is one transaction.
type Starts interface {
	// RecordOutcome stores how a main process ended. The start keeps its room.
	RecordOutcome(ctx context.Context, report worker.OutcomeReport) error
	// ConfirmEnd ends a start and gives its room back.
	ConfirmEnd(ctx context.Context, report worker.EndReport) error
	// StopStart marks a start so that it stops. The notice is for the worker of a
	// claimed start whose stop is new.
	StopStart(ctx context.Context, projectID, workloadID, startID string,
		grace time.Duration) (worker.Notice, error)
}

// Service takes reports on the server that holds the database lock.
type Service struct {
	// Starts is nil for a service that only takes reports.
	Starts  Starts
	records Records
	mu      sync.Mutex
	latest  map[string]saved
}

type saved struct {
	run, sequence int64
	wake          chan struct{}
}

// New remembers the highest saved pair for each worker until the server stops.
func New(records Records) *Service {
	return &Service{
		Starts: nil, records: records, mu: sync.Mutex{}, latest: make(map[string]saved),
	}
}

// StopStart asks a start of a workload to stop, with grace between TERM and
// KILL. It's safe to repeat.
func (s *Service) StopStart(
	ctx context.Context, projectID, workloadID, startID string, grace time.Duration,
) error {
	_, err := s.Starts.StopStart(ctx, projectID, workloadID, startID, grace)

	return err
}

// Report saves the report. On success the caller releases its hold on the
// database and calls the returned function, even if ctx ended during the save.
func (s *Service) Report(ctx context.Context, report worker.Report) (func(), error) {
	err := s.records.SaveWorkerReport(ctx, report)
	if err != nil {
		return nil, err
	}

	return func() { s.wait(ctx, report.ID, int64(report.Run), int64(report.Sequence)) }, nil
}

func (s *Service) wait(ctx context.Context, identifier string, run, sequence int64) {
	s.mu.Lock()

	// Two saves can reach the wait in the opposite order.
	last := s.latest[identifier]
	if !worker.Newer(run, sequence, last.run, last.sequence) {
		s.mu.Unlock()

		return
	}

	if last.wake != nil {
		close(last.wake)
	}

	wake := make(chan struct{})
	s.latest[identifier] = saved{run, sequence, wake}
	s.mu.Unlock()

	select {
	case <-wake:
		return
	case <-ctx.Done():
	}

	s.mu.Lock()
	if s.latest[identifier].wake == wake {
		s.latest[identifier] = saved{run, sequence, nil}
	}
	s.mu.Unlock()
}
