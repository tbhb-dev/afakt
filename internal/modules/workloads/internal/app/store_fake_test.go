// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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

// The calls of the store that tests make fail, and words that they repeat.
const (
	callLockWorker   = "LockWorker"
	callLockWorkload = "LockWorkload"
	callLockInstance = "LockInstance"
	callSaveInstance = "SaveInstance"
	fakeNUID         = "nuid"
	otherName        = "other"
	endStep          = "end"
	unknownRef       = "unknown"
)

// The ranks of the rows that a transaction locks, in their order.
const (
	workerRank = iota + 1
	workloadRank
	instanceRank
)

// memory is a server's store in memory. It runs one transaction at a time, rolls
// back a failed one, and notes a lock outside a transaction or out of order.
type memory struct {
	app.Store // Nil. It panics for a call that a test doesn't expect.

	mu        sync.Mutex
	rows      map[string]domain.WorkerRow
	records   map[string]workloads.WorkerRecord
	workloads map[string]workloads.WorkloadRecord
	instances map[string]domain.InstanceRecord
	// What a preparation reads of an instance.
	needs map[string]workloads.Preparation

	rank int // Of the newest lock in the open transaction.
	// A removal locks each of its workloads after the instance of the one before.
	removing bool
	broken   []error
	fail     string // The call that fails, with errDown.
}

func newMemory() *memory {
	return &memory{
		Store:     nil,
		mu:        sync.Mutex{},
		rows:      map[string]domain.WorkerRow{},
		records:   map[string]workloads.WorkerRecord{},
		workloads: map[string]workloads.WorkloadRecord{},
		instances: map[string]domain.InstanceRecord{},
		needs:     map[string]workloads.Preparation{},
		rank:      0,
		removing:  false,
		broken:    nil,
		fail:      "",
	}
}

func (m *memory) InTx(ctx context.Context, work func(context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rows, records := maps.Clone(m.rows), maps.Clone(m.records)
	parents, instances := maps.Clone(m.workloads), maps.Clone(m.instances)
	m.rank, m.removing = 0, false

	err := work(context.WithValue(ctx, txKey{}, true))
	if err != nil {
		m.rows, m.records, m.workloads, m.instances = rows, records, parents, instances
	}

	return err
}

func (m *memory) LockWorker(ctx context.Context, key string) (domain.WorkerRow, error) {
	err := m.call(ctx, callLockWorker, workerRank)

	row, found := m.rows[key]
	if err == nil && !found {
		err = workloads.ErrWorkerNotFound
	}

	return row, err
}

func (m *memory) InstanceWorkload(ctx context.Context, key string) (string, error) {
	err := m.call(ctx, "InstanceWorkload", 0)

	instance, found := m.instances[key]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return instance.WorkloadID, err
}

func (m *memory) LockWorkload(ctx context.Context, key string) (workloads.WorkloadRecord, error) {
	if m.removing {
		m.rank = workerRank
	}

	return m.workloads[key], m.call(ctx, callLockWorkload, workloadRank)
}

func (m *memory) LockInstance(ctx context.Context, key string) (domain.InstanceRecord, error) {
	err := m.call(ctx, callLockInstance, instanceRank)

	instance, found := m.instances[key]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return instance, err
}

func (m *memory) SaveInstance(ctx context.Context, instance domain.InstanceRecord) error {
	err := m.call(ctx, callSaveInstance, instanceRank)
	if err == nil {
		instance.Revision++
		m.instances[instance.ID] = instance
	}

	return err
}

func (m *memory) SaveProgress(ctx context.Context, instance domain.InstanceRecord) error {
	err := m.call(ctx, "SaveProgress", instanceRank)
	if err == nil {
		m.instances[instance.ID] = instance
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

func (m *memory) NextControl(ctx context.Context, key string) (int64, error) {
	err := m.call(ctx, "NextControl", 0)
	row := m.rows[key]

	if err == nil {
		row.Control++
		m.rows[key] = row
	}

	return row.Control, err
}

func (m *memory) ReadPreparation(
	ctx context.Context, claim workloads.Claim,
) (app.PreparationRow, error) {
	defer m.lookup(ctx)()

	err := m.call(ctx, "ReadPreparation", 0)

	instance, found := m.instances[claim.InstanceID]
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return app.PreparationRow{
		Instance:   instance,
		Worker:     m.worker(claim.WorkerID),
		Needs:      m.needs[claim.InstanceID],
		Unreadable: nil,
	}, err
}

func (m *memory) ReadInstance(
	ctx context.Context, project, workload, key string,
) (workloads.Instance, error) {
	defer m.lookup(ctx)()

	err := m.call(ctx, "ReadInstance", 0)

	instance, found := m.instances[key]
	if err == nil && (!found || instance.ProjectID != project || instance.WorkloadID != workload) {
		return workloads.Instance{}, workloads.ErrWorkloadNotFound
	}

	return instance.Instance, err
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

func (m *memory) OpenInstances(ctx context.Context, key string) ([]domain.InstanceRecord, error) {
	err := m.call(ctx, "OpenInstances", 0)

	return m.ordered(func(s domain.InstanceRecord) bool {
		return s.WorkerID == key &&
			(s.State == workloads.InstanceReserved || s.State == workloads.InstanceClaimed)
	}), err
}

func (m *memory) Deletions(ctx context.Context, key string) ([]workloads.Deletion, error) {
	defer m.lookup(ctx)()

	var found []workloads.Deletion

	for id, record := range m.workloads {
		if record.DeletionWorkerID == key {
			found = append(
				found,
				workloads.Deletion{WorkloadID: id, Number: record.DeletionControl},
			)
		}
	}

	slices.SortFunc(found, func(a, b workloads.Deletion) int {
		return cmp.Compare(a.Number, b.Number)
	})

	return found, m.call(ctx, "Deletions", 0)
}

func (m *memory) ReservedInstances(ctx context.Context) ([]domain.InstanceRecord, error) {
	defer m.lookup(ctx)()

	return m.ordered(func(s domain.InstanceRecord) bool {
		return s.State == workloads.InstanceReserved
	}), m.call(ctx, "ReservedInstances", 0)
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

func (m *memory) HeldWorkloads(ctx context.Context, key string) (workloads.Held, error) {
	defer m.lookup(ctx)()

	return m.held(key), m.call(ctx, "HeldWorkloads", 0)
}

func (m *memory) LockWorkerRevision(ctx context.Context, key string, revision uint64) error {
	err := m.call(ctx, "LockWorkerRevision", workerRank)
	m.removing = true

	if err == nil && (m.rows[key].Removed || m.records[key].Revision != revision) {
		err = workloads.ErrStale
	}

	return err
}

func (m *memory) TouchedWorkloads(ctx context.Context, worker string) ([]string, error) {
	var ids []string

	for _, id := range slices.Sorted(maps.Keys(m.workloads)) {
		open := m.openInstance(id)
		if domain.HeldOn(m.workloads[id], open, worker) || open != nil && open.WorkerID == worker {
			ids = append(ids, id)
		}
	}

	return ids, m.call(ctx, "TouchedWorkloads", 0)
}

func (m *memory) LockOpenInstance(
	ctx context.Context, workload string,
) (domain.InstanceRecord, bool, error) {
	err := m.call(ctx, "LockOpenInstance", instanceRank)

	instance := m.openInstance(workload)
	if instance == nil {
		return domain.InstanceRecord{}, false, err
	}

	return *instance, true, err
}

func (m *memory) MarkWorkerRemoved(ctx context.Context, key string, _ time.Time) error {
	err := m.call(ctx, "MarkWorkerRemoved", 0)
	if err == nil {
		row := m.rows[key]
		row.Removed = true
		m.rows[key] = row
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
		m.broken = append(m.broken, fmt.Errorf("%w: %s", errPort, name))
	}

	m.rank = max(m.rank, rank)

	return nil
}

// lookup reads outside a transaction, which the mutex of InTx doesn't guard yet.
func (m *memory) lookup(ctx context.Context) func() {
	if ctx.Value(txKey{}) != nil {
		return func() {}
	}

	m.mu.Lock()

	return m.mu.Unlock
}

func (m *memory) worker(key string) domain.WorkerRow {
	row, found := m.rows[key]
	if !found {
		row.Removed = true
	}

	return row
}

// ordered returns the instances that keep has, in the order of their workloads.
func (m *memory) ordered(keep func(domain.InstanceRecord) bool) []domain.InstanceRecord {
	found := slices.DeleteFunc(
		slices.Collect(maps.Values(m.instances)),
		func(s domain.InstanceRecord) bool {
			return !keep(s)
		},
	)
	slices.SortFunc(found, func(a, b domain.InstanceRecord) int {
		return cmp.Compare(a.WorkloadID, b.WorkloadID)
	})

	return found
}

// held are the workloads that the server has on a worker.
func (m *memory) held(worker string) workloads.Held {
	var held workloads.Held

	for _, id := range slices.Sorted(maps.Keys(m.workloads)) {
		if domain.HeldOn(m.workloads[id], m.openInstance(id), worker) {
			held.Workloads = append(held.Workloads, workloads.HeldWorkload{
				ID: id, Name: "", State: string(m.workloads[id].State),
			})
			held.Total++
		}
	}

	return held
}

func (m *memory) openInstance(workload string) *domain.InstanceRecord {
	for _, instance := range m.instances {
		if instance.WorkloadID == workload && instance.State != workloads.InstanceEnded {
			return &instance
		}
	}

	return nil
}

// addWorker registers a worker whose latest run is run.
func (m *memory) addWorker(key string, run int64) {
	m.rows[key] = domain.WorkerRow{
		ID: key, Name: key + "-name", Run: run, Sequence: 1, Control: 0, Removed: false,
		ReportedAt: time.Now(),
	}

	var record workloads.WorkerRecord

	record.ID, record.Name, record.Revision = key, key+"-name", 1
	m.records[key] = record
}

// reserve adds a workload with an instance that's reserved for a worker.
func (m *memory) reserve(workload, key, worker string) {
	var (
		record   workloads.WorkloadRecord
		instance domain.InstanceRecord
	)

	record.ID, record.ProjectID, record.State = workload, projectID, workloads.WorkloadWaiting
	instance.ID, instance.WorkloadID, instance.ProjectID = key, workload, projectID
	instance.State, instance.WorkerID, instance.Reservation = workloads.InstanceReserved, worker, 1
	instance.ReservedAt = time.Now()
	record.Spec, instance.Command = "{}", "[]"
	m.workloads[workload], m.instances[key] = record, instance
}

func (m *memory) instance(key string) domain.InstanceRecord {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.instances[key]
}

// name is the ID of the nth worker, workload or instance of a test.
func name(kind string, n int) string { return kind + strconv.Itoa(n) }
