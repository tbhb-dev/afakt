// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workers registers workers and refreshes their reports.
package workers

import (
	"context"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Records saves a complete report in one transaction.
type Records interface {
	SaveWorkerReport(ctx context.Context, report worker.Report) error
}

// Service takes reports on the server that holds the database lock.
type Service struct {
	records Records
	mu      sync.Mutex
	latest  map[string]saved
}

type saved struct {
	run, sequence int64
	wake          chan struct{}
	removed       bool // Nothing sets it back.
}

// New remembers the highest saved pair for each worker until the server stops.
func New(records Records) *Service {
	return &Service{records: records, mu: sync.Mutex{}, latest: make(map[string]saved)}
}

// Report saves the report. On success the caller releases its hold on the
// database and calls the returned function, even if ctx ended during the save.
// That function waits, and says whether somebody has removed the worker by then.
func (s *Service) Report(ctx context.Context, report worker.Report) (func() bool, error) {
	err := s.records.SaveWorkerReport(ctx, report)
	if err != nil {
		return nil, err
	}

	return func() bool {
		s.wait(ctx, report.ID, int64(report.Run), int64(report.Sequence))

		s.mu.Lock()
		defer s.mu.Unlock()

		return s.latest[report.ID].removed
	}, nil
}

// remove ends the open report of a removed worker. The mark stays for a report that
// was saved before the removal and starts to wait after it.
func (s *Service) remove(identifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	last := s.latest[identifier]
	if last.wake != nil {
		close(last.wake)
	}

	s.latest[identifier] = saved{last.run, last.sequence, nil, true}
}

func (s *Service) wait(ctx context.Context, identifier string, run, sequence int64) {
	s.mu.Lock()

	// Two saves can reach the wait in the opposite order.
	last := s.latest[identifier]
	if last.removed || !worker.Newer(run, sequence, last.run, last.sequence) {
		s.mu.Unlock()

		return
	}

	if last.wake != nil {
		close(last.wake)
	}

	wake := make(chan struct{})
	s.latest[identifier] = saved{run, sequence, wake, false}
	s.mu.Unlock()

	select {
	case <-wake:
		return
	case <-ctx.Done():
	}

	s.mu.Lock()
	if s.latest[identifier].wake == wake {
		s.latest[identifier] = saved{run, sequence, nil, false}
	}
	s.mu.Unlock()
}
