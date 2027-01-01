// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// Server is one server on a database: the store, and the use cases that decide
// what it writes. The contracts call it as a request would.
type Server struct {
	*store.Store

	claims    app.Claims
	reports   *app.ReportService
	directory *app.Directory
	database  *database.DB
	requests  *app.InstanceRequests
}

// NewServer returns a server on an open database.
func NewServer(opened *database.DB) *Server {
	requests := app.NewInstanceRequests()
	records := store.New(opened.For("workloads"), opened, requests)
	deps := depending(records)
	reports := app.NewReportService(deps, "test")

	return &Server{
		Store: records, claims: app.NewClaims(deps), reports: reports,
		directory: app.NewDirectory(deps, "test", reports), database: opened, requests: requests,
	}
}

// depending has what the use cases of these contracts call: the store.
func depending(records app.Store) app.Deps {
	var deps app.Deps

	deps.Store = records
	deps.Audit = unrecorded{}

	return deps
}

// What a stand-in worker says of its computer, and the name of a case.
const (
	testOS        = "linux"
	testArch      = "amd64"
	anotherWorker = "another worker"
)

// unrecorded takes every audit record, for contracts that don't look at them.
type unrecorded struct{}

func (unrecorded) Log(context.Context, audit.Record) error { return nil }

// Close closes the server's database.
func (s *Server) Close() error { return errors.Join(s.database.Close()) }

// Connected checks the database's pool.
func (s *Server) Connected(ctx context.Context) bool { return s.database.Connected(ctx) }

// Record returns one workload of a project, also one that has ended.
func (s *Server) Record(
	ctx context.Context, projectID, id string,
) (workloads.WorkloadRecord, error) {
	found, err := s.GetWorkloadsByIDs(ctx, projectID, []string{id})

	switch {
	case err != nil:
		return workloads.WorkloadRecord{}, err
	case len(found) == 0:
		return workloads.WorkloadRecord{}, workloads.ErrWorkloadNotFound
	default:
		return found[0], nil
	}
}

// SaveWorkerReport takes a report, without the wait for its answer. A worker that
// these contracts haven't seen joins first, as every worker does before it reports.
func (s *Server) SaveWorkerReport(ctx context.Context, report workloads.Report) error {
	err := s.Enroll(ctx, report.ID, report.Name)
	if err != nil {
		return err
	}

	return s.Report(ctx, report)
}

// Report takes a report of whoever says to be its worker.
func (s *Server) Report(ctx context.Context, report workloads.Report) error {
	_, err := s.reports.Report(ctx, report)

	return errors.Join(err)
}

// Enroll writes the row of a joined worker that hasn't reported yet. It changes
// nothing for a worker that has a row.
func (s *Server) Enroll(ctx context.Context, workerID, name string) error {
	var joined workloads.Report

	joined.ID, joined.Name, joined.Version = workerID, name, "test"
	joined.OS, joined.Architecture = testOS, testArch
	joined.NotReadyReason = workloads.NoReports

	// The worker's own ID stands in for its lasting key, which only has to differ.
	_, err := s.AddJoinedWorker(ctx, joined, []byte(workerID), time.Now())

	return errors.Join(err)
}

// ReportAnswer returns what the answer to a saved report says.
func (s *Server) ReportAnswer(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	answer, err := s.reports.Answer(ctx, report)

	return answer, errors.Join(err)
}

// Claim is [app.Claims.Claim].
func (s *Server) Claim(
	ctx context.Context, claim workloads.Claim,
) (workloads.ClaimAnswer, error) {
	answer, err := s.claims.Claim(ctx, claim)

	return answer, errors.Join(err)
}

// Vouch is [app.Claims.Vouch].
func (s *Server) Vouch(
	ctx context.Context, workerID string, run int64, instanceID string,
) (workloads.Vouched, error) {
	vouched, err := s.claims.Vouch(ctx, workerID, run, instanceID)

	return vouched, errors.Join(err)
}

// Current is [app.Claims.Current].
func (s *Server) Current(
	ctx context.Context, workloadID string, number int64,
) (workloads.CurrentInstance, error) {
	current, err := s.claims.Current(ctx, workloadID, number)

	return current, errors.Join(err)
}

// RecordWorkspace is [app.Claims.RecordWorkspace].
func (s *Server) RecordWorkspace(
	ctx context.Context, workloadID string, number int64, status workloads.WorkspaceStatus,
) error {
	return errors.Join(s.claims.RecordWorkspace(ctx, workloadID, number, status))
}

// Preparation is [app.Claims.Preparation].
func (s *Server) Preparation(
	ctx context.Context, claim workloads.Claim,
) (workloads.Preparation, error) {
	needs, err := s.claims.Preparation(ctx, claim)

	return needs, errors.Join(err)
}

// Refuse is [app.Claims.Refuse].
func (s *Server) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	return errors.Join(s.claims.Refuse(ctx, refusal))
}

// RecordOutcome is [app.Claims.RecordOutcome].
func (s *Server) RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error {
	return errors.Join(s.claims.RecordOutcome(ctx, report))
}

// ConfirmEnd is [app.Claims.ConfirmEnd].
func (s *Server) ConfirmEnd(ctx context.Context, report workloads.EndReport) error {
	return errors.Join(s.claims.ConfirmEnd(ctx, report))
}

// noticed keeps the control number that a stop takes, which is what its worker
// learns it with.
type noticed struct {
	*store.Store

	notice workloads.Notice
}

func (n *noticed) NextControl(ctx context.Context, workerID string) (int64, error) {
	number, err := n.Store.NextControl(ctx, workerID)
	n.notice = workloads.Notice{WorkerID: workerID, Number: number}

	return number, errors.Join(err)
}

// StopInstance stops an instance, and returns what its worker has to learn of.
func (s *Server) StopInstance(
	ctx context.Context, projectID, workloadID, instanceID string, grace time.Duration,
) (workloads.Notice, error) {
	var records noticed

	records.Store = s.Store
	service := app.NewReportService(depending(&records), "test")
	err := service.StopInstance(ctx, projectID, workloadID, instanceID, grace)

	return records.notice, errors.Join(err)
}

// RemoveWorker removes a worker by its ID.
func (s *Server) RemoveWorker(
	ctx context.Context, id string, revision uint64, force bool,
) (workloads.Held, error) {
	removal, err := s.directory.Remove(ctx, id, id, revision, force)

	return removal.Lost, errors.Join(err)
}

// WithdrawStale looks at reservations at now for a server that has watched since watching.
func (s *Server) WithdrawStale(ctx context.Context, now, watching time.Time) error {
	watcher := app.NewWatcher(depending(s.Store), watching)

	return errors.Join(watcher.Look(ctx, now))
}

// Database is one new database of the contracts, with the module's tables.
type Database struct {
	// Open returns another server on the database.
	Open func(t *testing.T) *Server
	// OpenSet opens one with another set of the module's migrations.
	OpenSet func(t *testing.T, set fs.FS) *Server
	// Driver and Path open a second connection to it, with database/sql.
	Driver, Path string
}
