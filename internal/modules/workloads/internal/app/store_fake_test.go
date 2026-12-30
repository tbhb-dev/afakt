// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The broken rules of the port that a memory notes.
var errPort = errors.New("the use case broke a rule of the store port")

// errDown is a store that fails.
var errDown = errors.New("down")

type txKey struct{}

// The ranks of the rows that a transaction locks, in their order.
const (
	workerRank = iota + 1
	workloadRank
	startRank
)

// memory is a server's store in memory. It runs one transaction at a time, rolls
// back a failed one, and notes a lock outside a transaction or out of order.
type memory struct {
	app.Store // Nil. It panics for a call that a test doesn't expect.

	mu        sync.Mutex
	rows      map[string]domain.WorkerRow
	records   map[string]workloads.WorkerRecord
	workloads map[string]workloads.WorkloadRecord
	starts    map[string]domain.StartRecord
	// What a preparation and an input read of a start.
	needs map[string]workloads.Preparation
	input map[string]workloads.StoredPart

	rank int // Of the newest lock in the open transaction.
	// A removal locks each of its workloads after the start of the one before.
	removing bool
	broken []error
	fail   string // The call that fails, with errDown.
}

func newMemory() *memory {
	return &memory{
		Store: nil, mu: sync.Mutex{},
		rows: map[string]domain.WorkerRow{}, records: map[string]workloads.WorkerRecord{},
		workloads: map[string]workloads.WorkloadRecord{}, starts: map[string]domain.StartRecord{},
		needs: map[string]workloads.Preparation{}, input: map[string]workloads.StoredPart{},
		rank: 0, removing: false, broken: nil, fail: "",
	}
}

func (m *memory) InTx(ctx context.Context, fn func(context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rows, records := maps.Clone(m.rows), maps.Clone(m.records)
	parents, starts := maps.Clone(m.workloads), maps.Clone(m.starts)
	m.rank, m.removing = 0, false

	err := fn(context.WithValue(ctx, txKey{}, true))
	if err != nil {
		m.rows, m.records, m.workloads, m.starts = rows, records, parents, starts
	}

	return err
}

// call runs the rules of every call: a failure that a test asks for, and the
// lock that a call takes or needs.
func (m *memory) call(ctx context.Context, name string, rank int) error {
	if m.fail == name {
		return errDown
	}

	if rank == 0 {
		return nil
	}

	if ctx.Value(txKey{}) == nil || rank < m.rank {
		m.broken = append(m.broken, errors.Join(errPort, errors.New(name)))
	}

	m.rank = max(m.rank, rank)

	return nil
}

func (m *memory) LockWorker(ctx context.Context, id string) (domain.WorkerRow, error) {
	err := m.call(ctx, "LockWorker", workerRank)

	row, found := m.rows[id]
	if err == nil && !found {
		err = workloads.ErrWorkerNotFound
	}

	return row, err
}

func (m *memory) StartWorkload(ctx context.Context, id string) (string, error) {
	err := m.call(ctx, "StartWorkload", 0)

	start, found := m.starts[id]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return start.WorkloadID, err
}

func (m *memory) LockWorkload(ctx context.Context, id string) (workloads.WorkloadRecord, error) {
	if m.removing {
		m.rank = workerRank
	}

	return m.workloads[id], m.call(ctx, "LockWorkload", workloadRank)
}

func (m *memory) LockStart(ctx context.Context, id string) (domain.StartRecord, error) {
	err := m.call(ctx, "LockStart", startRank)

	start, found := m.starts[id]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return start, err
}

func (m *memory) SaveStart(ctx context.Context, start domain.StartRecord) error {
	err := m.call(ctx, "SaveStart", startRank)
	if err == nil {
		start.Revision++
		m.starts[start.ID] = start
	}

	return err
}

func (m *memory) SaveProgress(ctx context.Context, start domain.StartRecord) error {
	err := m.call(ctx, "SaveProgress", startRank)
	if err == nil {
		m.starts[start.ID] = start
	}

	return err
}

func (m *memory) SaveWorkload(ctx context.Context, record workloads.WorkloadRecord) error {
	err := m.call(ctx, "SaveWorkload", 0)
	if err == nil {
		record.Revision++
		m.workloads[record.ID] = record
	}

	return err
}

func (m *memory) NextControl(ctx context.Context, id string) (int64, error) {
	err := m.call(ctx, "NextControl", 0)
	row := m.rows[id]

	if err == nil {
		row.Control++
		m.rows[id] = row
	}

	return row.Control, err
}

// lookup reads outside a transaction, which the mutex of InTx doesn't guard yet.
func (m *memory) lookup(ctx context.Context) func() {
	if ctx.Value(txKey{}) != nil {
		return func() {}
	}

	m.mu.Lock()

	return m.mu.Unlock
}

func (m *memory) worker(id string) domain.WorkerRow {
	row, found := m.rows[id]
	if !found {
		row.Removed = true
	}

	return row
}

func (m *memory) ReadPreparation(
	ctx context.Context, claim workloads.Claim,
) (app.PreparationRow, error) {
	defer m.lookup(ctx)()

	err := m.call(ctx, "ReadPreparation", 0)

	start, found := m.starts[claim.StartID]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return app.PreparationRow{
		Start: start, Worker: m.worker(claim.WorkerID), Needs: m.needs[claim.StartID], Unreadable: nil,
	}, err
}

func (m *memory) ReadStart(
	ctx context.Context, project, workload, id string,
) (workloads.Start, error) {
	defer m.lookup(ctx)()

	err := m.call(ctx, "ReadStart", 0)

	start, found := m.starts[id]
	if err == nil && (!found || start.ProjectID != project || start.WorkloadID != workload) {
		return workloads.Start{}, workloads.ErrWorkloadNotFound
	}

	return start.Start, err
}

func (m *memory) GetWorkloadsByIDs(
	_ context.Context, project string, ids []string,
) ([]workloads.WorkloadRecord, error) {
	var found []workloads.WorkloadRecord

	for _, id := range ids {
		if record, there := m.workloads[id]; there && record.ProjectID == project {
			found = append(found, record)
		}
	}

	if m.fail == "GetWorkloadsByIDs" {
		return nil, errDown
	}

	return found, nil
}

func (m *memory) LockOrRegisterWorker(
	ctx context.Context, report workloads.Report,
) (domain.WorkerRow, bool, error) {
	err := m.call(ctx, "LockOrRegisterWorker", workerRank)

	row, found := m.rows[report.ID]
	if err == nil && !found {
		row = domain.WorkerRow{
			ID: report.ID, Name: report.Name, Run: report.Run, Sequence: int64(report.Sequence),
			Control: 0, Removed: false, ReportedAt: time.Now(),
		}
		m.rows[report.ID] = row
	}

	return row, !found, err
}

func (m *memory) SaveWorker(ctx context.Context, report workloads.Report) error {
	err := m.call(ctx, "SaveWorker", 0)
	if err == nil {
		row := m.rows[report.ID]
		row.Name, row.Run, row.Sequence = report.Name, report.Run, int64(report.Sequence)
		row.ReportedAt = time.Now()
		m.rows[report.ID] = row
	}

	return err
}

// ordered returns the starts that keep has, in the order of their workloads.
func (m *memory) ordered(keep func(domain.StartRecord) bool) []domain.StartRecord {
	found := slices.DeleteFunc(slices.Collect(maps.Values(m.starts)), func(s domain.StartRecord) bool {
		return !keep(s)
	})
	slices.SortFunc(found, func(a, b domain.StartRecord) int {
		return cmp.Compare(a.WorkloadID, b.WorkloadID)
	})

	return found
}

func (m *memory) OpenStarts(ctx context.Context, id string) ([]domain.StartRecord, error) {
	err := m.call(ctx, "OpenStarts", 0)

	return m.ordered(func(s domain.StartRecord) bool {
		return s.WorkerID == id &&
			(s.State == workloads.StartReserved || s.State == workloads.StartClaimed)
	}), err
}

func (m *memory) ReservedStarts(ctx context.Context) ([]domain.StartRecord, error) {
	defer m.lookup(ctx)()

	return m.ordered(func(s domain.StartRecord) bool {
		return s.State == workloads.StartReserved
	}), m.call(ctx, "ReservedStarts", 0)
}

func (m *memory) MarkNotPolling(ctx context.Context, id string, since time.Time) error {
	err := m.call(ctx, "MarkNotPolling", 0)
	if err == nil {
		record := m.records[id]
		record.NotPollingSince = since
		m.records[id] = record
	}

	return err
}

func (m *memory) NotPolling(ctx context.Context) ([]workloads.Unpolled, error) {
	defer m.lookup(ctx)()

	var found []workloads.Unpolled

	for _, id := range slices.Sorted(maps.Keys(m.records)) {
		if since := m.records[id].NotPollingSince; !since.IsZero() {
			found = append(found, workloads.Unpolled{ID: id, Since: since})
		}
	}

	return found, m.call(ctx, "NotPolling", 0)
}

func (m *memory) ClearNotPolling(ctx context.Context, id string, _ time.Time) error {
	defer m.lookup(ctx)()

	record := m.records[id]
	record.NotPollingSince = time.Time{}
	m.records[id] = record

	return m.call(ctx, "ClearNotPolling", 0)
}

func (m *memory) ReadWorker(ctx context.Context, ref string) (workloads.WorkerRecord, error) {
	defer m.lookup(ctx)()

	for id, record := range m.records {
		if (id == ref || record.Name == ref) && !m.rows[id].Removed {
			return record, nil
		}
	}

	return workloads.WorkerRecord{}, workloads.ErrWorkerNotFound
}

// held are the workloads that the server has on a worker.
func (m *memory) held(worker string) workloads.Held {
	var held workloads.Held

	for _, id := range slices.Sorted(maps.Keys(m.workloads)) {
		if domain.HeldOn(m.workloads[id], m.openStart(id), worker) {
			held.Workloads = append(held.Workloads, workloads.HeldWorkload{
				ID: id, Name: "", State: string(m.workloads[id].State),
			})
			held.Total++
		}
	}

	return held
}

func (m *memory) openStart(workload string) *domain.StartRecord {
	for _, start := range m.starts {
		if start.WorkloadID == workload && start.State != workloads.StartEnded {
			return &start
		}
	}

	return nil
}

func (m *memory) HeldWorkloads(ctx context.Context, id string) (workloads.Held, error) {
	defer m.lookup(ctx)()

	return m.held(id), m.call(ctx, "HeldWorkloads", 0)
}

func (m *memory) LockWorkerRevision(ctx context.Context, id string, revision uint64) error {
	err := m.call(ctx, "LockWorkerRevision", workerRank)
	m.removing = true
	if err == nil && (m.rows[id].Removed || m.records[id].Revision != revision) {
		err = workloads.ErrStale
	}

	return err
}

func (m *memory) TouchedWorkloads(ctx context.Context, worker string) ([]string, error) {
	var ids []string

	for _, id := range slices.Sorted(maps.Keys(m.workloads)) {
		open := m.openStart(id)
		if domain.HeldOn(m.workloads[id], open, worker) || open != nil && open.WorkerID == worker {
			ids = append(ids, id)
		}
	}

	return ids, m.call(ctx, "TouchedWorkloads", 0)
}

func (m *memory) LockOpenStart(
	ctx context.Context, workload string,
) (domain.StartRecord, bool, error) {
	err := m.call(ctx, "LockOpenStart", startRank)

	start := m.openStart(workload)
	if start == nil {
		return domain.StartRecord{}, false, err
	}

	return *start, true, err
}

func (m *memory) MarkWorkerRemoved(ctx context.Context, id string, _ time.Time) error {
	err := m.call(ctx, "MarkWorkerRemoved", 0)
	if err == nil {
		row := m.rows[id]
		row.Removed = true
		m.rows[id] = row
	}

	return err
}

// name is the ID of the nth worker, workload or start of a test.
func name(kind string, n int) string { return kind + strconv.Itoa(n) }

// addWorker registers a worker whose latest run is run.
func (m *memory) addWorker(id string, run int64) {
	m.rows[id] = domain.WorkerRow{
		ID: id, Name: id + "-name", Run: run, Sequence: 1, Control: 0, Removed: false,
		ReportedAt: time.Now(),
	}

	var record workloads.WorkerRecord

	record.ID, record.Name, record.Revision = id, id+"-name", 1
	m.records[id] = record
}

// reserve adds a workload with a start that's reserved for a worker.
func (m *memory) reserve(workload, id, worker string) {
	var (
		record workloads.WorkloadRecord
		start  domain.StartRecord
	)

	record.ID, record.ProjectID, record.State = workload, projectID, workloads.WorkloadWaiting
	start.ID, start.WorkloadID, start.ProjectID = id, workload, projectID
	start.State, start.WorkerID, start.Reservation = workloads.StartReserved, worker, 1
	start.ReservedAt = time.Now()
	m.workloads[workload], m.starts[id] = record, start
}

func (m *memory) start(id string) domain.StartRecord {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.starts[id]
}
