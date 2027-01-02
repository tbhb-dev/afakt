// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// reportStore is what reports, their answers and stops read and write.
type reportStore interface {
	ReportStore
	SchedulingStore
	StopStore
}

// ReportService refreshes the reports of joined workers, and tells them which
// instances to prepare or stop, on the server that holds the database lock.
type ReportService struct {
	// WaitLimit is set by tests. It runs once the report is registered to receive
	// wakeups and returns the maximum time to wait for one.
	WaitLimit func(workloads.Report) time.Duration //exhaustruct:optional

	store   reportStore
	version string
	tokens  CredentialTokens
	mu      sync.Mutex
	// latest has the highest saved pair of each worker.
	latest map[string]saved
	// controls has the latest offer or stop number notified for each worker.
	controls map[string]int64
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

// NewReportService remembers the highest saved pair for each worker until the
// server stops.
func NewReportService(d Deps, version string) *ReportService {
	return &ReportService{
		store:    d.Store,
		version:  version,
		tokens:   d.CredentialTokens,
		mu:       sync.Mutex{},
		latest:   make(map[string]saved),
		controls: make(map[string]int64),
		told:     make(map[string]int64),
	}
}

// StopInstance asks an instance of a workload to stop, with grace between TERM and
// KILL, and wakes the open report of its worker. It's safe to repeat.
func (s *ReportService) StopInstance(
	ctx context.Context, projectID, workloadID, instanceID string, grace time.Duration,
) error {
	notice, err := stopInstance(ctx, s.store, stopKeys{projectID, workloadID, instanceID}, grace)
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
// That function waits until the answer is due: when ctx ends, a newer report
// arrives, or there is a reservation or stop that the worker does not know of. It says whether
// somebody has removed the worker by then.
func (s *ReportService) Report(ctx context.Context, report workloads.Report) (func() bool, error) {
	err := s.save(ctx, report)
	if err != nil {
		return nil, err
	}

	if report.Complete && report.Allocatable.Workloads > 0 && report.NotReadyReason == "" {
		_, err = s.ReserveNext(ctx, report.ID)
		if err != nil {
			return nil, err
		}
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

// Answer returns what the answer to a report says now, after its wait: every
// reservation and stop of the worker, and a stop for each entry the server
// does not know. It reads both lists and their control number under the worker lock.
func (s *ReportService) Answer(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	var answer workloads.Answer

	err := s.store.InTx(ctx, func(ctx context.Context) error {
		worker, err := s.store.LockWorker(ctx, report.ID)
		if err != nil {
			return errors.Join(err)
		}

		if worker.Run > report.Run {
			return workloads.ErrRunSuperseded
		}

		if worker.Run != report.Run || worker.Sequence != int64(report.Sequence) {
			answer.Replaced = true

			return nil
		}

		open, err := s.store.OpenInstances(ctx, report.ID)
		if err != nil {
			return errors.Join(err)
		}

		answer.Control, answer.Stops = worker.Control, domain.AnswerStops(open, report.Instances)
		answer.Reserved = domain.AnswerOffers(open)

		return nil
	})
	if err != nil {
		return workloads.Answer{}, errors.Join(err)
	}

	if report.Control == nil {
		s.mu.Lock()
		s.told[report.ID] = max(s.told[report.ID], answer.Control)
		s.mu.Unlock()
	}

	return answer, nil
}

// save keeps the newest report of a live worker, and what it says about the
// worker's instances, in one transaction. A report never makes a worker and never
// renames one. It fails with [workloads.ErrRemoved] for a removed worker,
// [workloads.ErrRunSuperseded] for a run below the newest, and
// [workloads.ErrWorkerNotFound] for a worker that never joined.
func (s *ReportService) save(ctx context.Context, report workloads.Report) error {
	err := s.store.InTx(ctx, func(ctx context.Context) error {
		worker, err := s.store.LockWorker(ctx, report.ID)

		switch {
		case err != nil:
			return errors.Join(err)
		// Before anything else, so that no report brings a removed worker back.
		case worker.Removed:
			return workloads.ErrRemoved
		case report.Run < worker.Run:
			return workloads.ErrRunSuperseded
		case !workloads.Newer(report.Run, int64(report.Sequence), worker.Run, worker.Sequence):
			return nil
		}

		err = s.store.SaveWorker(ctx, report)
		if err != nil {
			return err
		}

		return s.applyInstances(ctx, report)
	})

	return errors.Join(err)
}

// applyInstances writes what a new report says about the worker's instances. The caller
// holds the worker's row. It locks their workloads in the order of their IDs,
// whatever the order of the report's entries.
func (s *ReportService) applyInstances(ctx context.Context, report workloads.Report) error {
	entries := make(map[string][]workloads.InstanceReport, len(report.Instances))
	for _, entry := range report.Instances {
		entries[entry.ID] = append(entries[entry.ID], entry)
	}

	open, err := s.store.OpenInstances(ctx, report.ID)
	if err != nil {
		return err
	}

	for _, instance := range open {
		err = s.applyInstance(ctx, report, instance, entries[instance.ID])
		if err != nil {
			return err
		}
	}

	return nil
}

// applyInstance writes what the report's entries say about one instance. A claimed
// instance that a complete report leaves out is lost.
func (s *ReportService) applyInstance(
	ctx context.Context, report workloads.Report, instance domain.InstanceRecord,
	entries []workloads.InstanceReport,
) error {
	lost := len(entries) == 0 && domain.CoveredBy(instance, report)
	if len(entries) == 0 && !lost {
		return nil
	}

	workload, err := s.store.LockWorkload(ctx, instance.WorkloadID)
	if err == nil {
		instance, err = s.store.LockInstance(ctx, instance.ID)
	}

	if err != nil {
		return errors.Join(err)
	}

	if lost {
		ended, changed := domain.End(instance, domain.Lost(""), time.Now())
		if !changed {
			return nil
		}

		return saveInstance(ctx, s.store, workload, ended)
	}

	return s.applyEntries(ctx, workload, instance, entries)
}

func (s *ReportService) applyEntries(
	ctx context.Context, workload workloads.WorkloadRecord, instance domain.InstanceRecord,
	entries []workloads.InstanceReport,
) error {
	for _, entry := range entries {
		after, changed := domain.ApplyEntry(instance, entry, time.Now())
		if changed {
			instance = after

			err := s.saveEntry(ctx, instance)
			if err != nil {
				return err
			}
		}

		ran, runs := domain.RunWorkload(workload, instance, entry)
		if runs {
			workload = ran

			err := s.store.SaveWorkload(ctx, workload)
			if err != nil {
				return errors.Join(err)
			}
		}
	}

	return nil
}

// saveEntry writes what an entry changes. The progress of a preparation isn't a
// change that a reader of the instance sees, so it leaves the revision alone.
func (s *ReportService) saveEntry(ctx context.Context, instance domain.InstanceRecord) error {
	if instance.State == workloads.InstanceReserved {
		return errors.Join(s.store.SaveProgress(ctx, instance))
	}

	return errors.Join(s.store.SaveInstance(ctx, instance))
}

// known returns the newest control number that the worker knows of. A report
// without one counts as if it repeats the last answer's control number.
func (s *ReportService) known(report workloads.Report) int64 {
	if report.Control != nil {
		return *report.Control
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.told[report.ID]
}

// remove ends the open report of a removed worker. The mark stays for a report that
// was saved before the removal and starts to wait after it.
func (s *ReportService) remove(identifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	last := s.latest[identifier]
	if last.wake != nil {
		close(last.wake)
	}

	s.latest[identifier] = saved{last.run, last.sequence, last.control, nil, true}
}

// notify ends the wait of a worker's open report, unless the worker knows of the
// reservation or stop number already.
func (s *ReportService) notify(notice workloads.Notice) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.controls[notice.WorkerID] = max(s.controls[notice.WorkerID], notice.Number)

	last := s.latest[notice.WorkerID]
	if last.wake != nil && notice.Number > last.control {
		close(last.wake)
		last.wake = nil
		s.latest[notice.WorkerID] = last
	}
}

// due says whether the answer can't wait: the report is a replaced or superseded one,
// or a reservation or stop is new to the worker. A database error is reported by
// the answer after the wait.
func (s *ReportService) due(ctx context.Context, report workloads.Report, control int64) bool {
	report.Control = &control
	answer, err := s.Answer(ctx, report)

	return errors.Is(err, workloads.ErrRunSuperseded) ||
		err == nil && (answer.Replaced || answer.NewSince(control))
}

func (s *ReportService) wait(
	ctx context.Context,
	report workloads.Report,
	control int64,
	due bool,
) {
	identifier, run, sequence := report.ID, report.Run, int64(report.Sequence)

	s.mu.Lock()

	// Two saves can reach the wait in the opposite order.
	last := s.latest[identifier]
	if last.removed || !workloads.Newer(run, sequence, last.run, last.sequence) {
		s.mu.Unlock()

		return
	}

	if last.wake != nil {
		close(last.wake)
	}

	// A reservation or stop can have come between the save and this wait.
	if due || s.controls[identifier] > control {
		s.latest[identifier] = saved{run, sequence, control, nil, false}
		s.mu.Unlock()

		return
	}

	wake := make(chan struct{})
	s.latest[identifier] = saved{run, sequence, control, wake, false}
	s.mu.Unlock()

	if s.WaitLimit != nil {
		shorter, cancel := context.WithTimeout(ctx, s.WaitLimit(report))
		ctx = shorter

		defer cancel()
	}

	select {
	case <-wake:
		return
	case <-ctx.Done():
	}

	s.mu.Lock()
	if s.latest[identifier].wake == wake {
		s.latest[identifier] = saved{run, sequence, control, nil, false}
	}
	s.mu.Unlock()
}
