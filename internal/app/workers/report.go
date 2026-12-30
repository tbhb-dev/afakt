// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workers registers workers, refreshes their reports, and tells them
// which starts to stop.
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
	// Claim gives a reserved start to a worker, or says what stands.
	Claim(ctx context.Context, claim worker.Claim) (worker.ClaimAnswer, error)
	// Preparation returns what a worker needs to prepare a start that it holds.
	Preparation(ctx context.Context, claim worker.Claim) (worker.Preparation, error)
	// Refuse takes a worker's word that it doesn't take a reserved start.
	Refuse(ctx context.Context, refusal worker.Refusal) error
	// ReportAnswer returns what the answer to a saved report says.
	ReportAnswer(ctx context.Context, report worker.Report) (worker.Answer, error)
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
	Starts Starts
	// Reservations is what [Watch] looks at.
	Reservations Reservations
	// Stopping is closed when the server stops, and ends the wait of each report. It can
	// be nil.
	Stopping <-chan struct{}
	records  Records
	mu       sync.Mutex
	latest   map[string]saved
	// stops has the number of each worker's newest stop since the server started.
	stops map[string]int64
	// told has the newest number in an answer to a report without one.
	told map[string]int64
}

type saved struct {
	run, sequence int64
	// control is the newest number that the worker of the open report knows of.
	control int64
	wake    chan struct{}
	removed bool // Nothing sets it back.
}

// New remembers the highest saved pair for each worker until the server stops.
func New(records Records) *Service {
	return &Service{
		Starts:       nil,
		Reservations: nil,
		Stopping:     nil,
		records:      records,
		mu:           sync.Mutex{},
		latest:       make(map[string]saved),
		stops:        make(map[string]int64),
		told:         make(map[string]int64),
	}
}

// StopStart asks a start of a workload to stop, with grace between TERM and
// KILL, and wakes the open report of its worker. It's safe to repeat.
func (s *Service) StopStart(
	ctx context.Context, projectID, workloadID, startID string, grace time.Duration,
) error {
	notice, err := s.Starts.StopStart(ctx, projectID, workloadID, startID, grace)
	if err != nil {
		return err
	}

	if notice.Number > 0 {
		s.notify(notice)
	}

	return nil
}

// Report saves the report. On success the caller releases its hold on the
// database and calls the returned function, even if ctx ended during the save.
// That function waits until the answer is due: when ctx ends, the server stops, a
// newer report arrives, or there's a stop that the worker doesn't know of. It says whether
// somebody has removed the worker by then.
func (s *Service) Report(ctx context.Context, report worker.Report) (func() bool, error) {
	err := s.records.SaveWorkerReport(ctx, report)
	if err != nil {
		return nil, err
	}

	control := s.known(report)
	due := s.due(ctx, report, control)

	return func() bool {
		s.wait(ctx, report, control, due)

		s.mu.Lock()
		defer s.mu.Unlock()

		return s.latest[report.ID].removed
	}, nil
}

// Answer returns what the answer to a report says now, after its wait.
func (s *Service) Answer(ctx context.Context, report worker.Report) (worker.Answer, error) {
	if s.Starts == nil {
		return worker.Answer{Replaced: false, Control: 0, Stops: nil}, nil
	}

	answer, err := s.Starts.ReportAnswer(ctx, report)
	if err == nil && report.Control == nil {
		s.mu.Lock()
		s.told[report.ID] = max(s.told[report.ID], answer.Control)
		s.mu.Unlock()
	}

	return answer, err
}

// known returns the newest control number that the worker knows of. A report
// without one counts as if it repeats what the last answer said, so that a new
// stop ends its wait once, and a pending one leaves the ordinary pace.
func (s *Service) known(report worker.Report) int64 {
	if report.Control != nil {
		return *report.Control
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.told[report.ID]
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

	s.latest[identifier] = saved{last.run, last.sequence, last.control, nil, true}
}

// notify ends the wait of a worker's open report, unless the worker knows of the
// stop's number or a later one.
func (s *Service) notify(notice worker.Notice) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.stops[notice.WorkerID] = max(s.stops[notice.WorkerID], notice.Number)

	last := s.latest[notice.WorkerID]
	if last.wake != nil && notice.Number > last.control {
		close(last.wake)
		last.wake = nil
		s.latest[notice.WorkerID] = last
	}
}

// due says whether the answer can't wait: the report is a replaced one, or a
// stop from before its save is new to the worker. A database that fails here
// fails again for the answer, which reports it.
func (s *Service) due(ctx context.Context, report worker.Report, control int64) bool {
	report.Control = &control
	answer, err := s.Answer(ctx, report)

	return err == nil && (answer.Replaced || answer.NewSince(control))
}

func (s *Service) wait(ctx context.Context, report worker.Report, control int64, due bool) {
	identifier, run, sequence := report.ID, int64(report.Run), int64(report.Sequence)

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

	// A stop can have come between the save and this wait.
	if due || s.stops[identifier] > control {
		s.latest[identifier] = saved{run, sequence, control, nil, false}
		s.mu.Unlock()

		return
	}

	wake := make(chan struct{})
	s.latest[identifier] = saved{run, sequence, control, wake, false}
	s.mu.Unlock()

	select {
	case <-wake:
		return
	case <-s.Stopping:
	case <-ctx.Done():
	}

	s.mu.Lock()
	if s.latest[identifier].wake == wake {
		s.latest[identifier] = saved{run, sequence, control, nil, false}
	}
	s.mu.Unlock()
}
