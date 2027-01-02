// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Transactor runs a use case's reads and writes in one transaction.
type Transactor interface {
	// InTx runs fn in one transaction, which every call of the store with the
	// context that fn gets is part of. It commits if fn returns nil, and rolls
	// back and returns the error otherwise.
	InTx(ctx context.Context, fn func(context.Context) error) error
}

// Store is the server's records of the module. A store reads and writes, and the
// use cases ask the domain what to write.
//
// The rules compare IDs as text. A store returns each ID in its canonical form,
// with the prefix, and whoever calls a use case passes it in that form.
type Store interface {
	ClaimStore
	StopStore
	ReportStore
	ReservationStore
	SchedulingStore
	WorkerStore
	ContentRecords
	RecordStore
}

// InstanceRows are the rows that a change of an instance locks. Each Lock call is made
// inside InTx, holds its row until the end of the transaction, and they come in
// this order: the worker, the workload, the instance.
type InstanceRows interface {
	Transactor

	// LockWorker also returns a removed worker. It fails with
	// [workloads.ErrWorkerNotFound] without a row.
	LockWorker(ctx context.Context, workerID string) (domain.WorkerRow, error)
	LockWorkload(ctx context.Context, workloadID string) (workloads.WorkloadRecord, error)
	// LockInstance returns an instance with its output streams. It fails with
	// [workloads.ErrWorkloadNotFound].
	LockInstance(ctx context.Context, instanceID string) (domain.InstanceRecord, error)
	// SaveInstance writes a locked instance with its output streams, and raises its
	// revision. It creates the record of a stream that has none. It's the one call
	// that writes an end, and after the commit the store cuts the open requests of
	// an instance that it saved as ended, with [InstanceRequests].
	SaveInstance(ctx context.Context, instance domain.InstanceRecord) error
	// SaveWorkload writes a locked workload, and raises its revision.
	SaveWorkload(ctx context.Context, record workloads.WorkloadRecord) error
}

// ControlNumbers hands out a worker's control numbers that reservations, claims and stops share.
type ControlNumbers interface {
	// NextControl returns the next number of a locked worker.
	NextControl(ctx context.Context, workerID string) (int64, error)
}

// ClaimStore is what the messages of a worker about an instance read and write.
type ClaimStore interface {
	InstanceRows
	ControlNumbers

	// InstanceWorkload returns the workload of an instance, which never changes. It
	// fails with [workloads.ErrWorkloadNotFound].
	InstanceWorkload(ctx context.Context, instanceID string) (string, error)
	// ReadPreparation reads at one moment an instance, the row of the claim's worker
	// and what the instance needs. It fails with [workloads.ErrWorkloadNotFound]
	// for an instance that doesn't exist. A worker without a row reads as removed.
	ReadPreparation(ctx context.Context, claim workloads.Claim) (PreparationRow, error)
	// ReadHeld takes one snapshot of the instance, its spec and the sender.
	ReadHeld(ctx context.Context, claim workloads.Claim) (HeldRow, error)
	// SaveWorkspace writes what the workspace of a locked workload started with,
	// and raises the workload's revision.
	SaveWorkspace(ctx context.Context, workloadID string, status workloads.WorkspaceStatus) error
	// ReadCurrentInstance reads, without a lock, the instance with this number if
	// it's the workload's newest, it hasn't ended, and a worker that nobody has
	// removed has claimed it. It fails with [workloads.ErrInstanceNotCurrent].
	ReadCurrentInstance(ctx context.Context, workloadID string, number int64) (
		workloads.CurrentInstance, error)
}

// HeldRow is the snapshot against which an instance's input is read.
type HeldRow struct {
	Instance domain.InstanceRecord
	Worker   domain.WorkerRow
	Spec     workloads.StoredSpec
}

// PreparationRow is what a preparation reads.
type PreparationRow struct {
	Instance domain.InstanceRecord
	Worker   domain.WorkerRow
	// Needs is read from the workload's spec, and its ImageDigest is empty while
	// nobody has looked it up. Unreadable says why the spec gives no image or
	// size. It never quotes the spec, which can hold private data.
	Needs      workloads.Preparation
	Unreadable error
}

// StopStore is what a stop reads and writes.
type StopStore interface {
	InstanceRows
	ControlNumbers

	// ReadInstance reads an instance of a workload in a project at one moment, without a
	// lock. It fails with [workloads.ErrWorkloadNotFound].
	ReadInstance(
		ctx context.Context,
		projectID, workloadID, instanceID string,
	) (workloads.Instance, error)
}

// ReportStore is what a worker's report and its answer read and write.
type ReportStore interface {
	InstanceRows

	// LockWorker locks a worker's row, also one of a removed worker. It fails with
	// [workloads.ErrWorkerNotFound] without a row.
	LockWorker(ctx context.Context, workerID string) (domain.WorkerRow, error)
	// SaveWorker writes a newer report on a locked worker. It leaves the name alone.
	SaveWorker(ctx context.Context, report workloads.Report) error
	// OpenInstances returns the reserved and claimed instances of a locked worker, in
	// the order of their workloads' IDs. None of them changes its state while the
	// worker is locked.
	OpenInstances(ctx context.Context, workerID string) ([]domain.InstanceRecord, error)
	// SaveProgress writes what the worker's reports say of a locked reserved
	// instance: the listed reservation, the progress and its time. It leaves the
	// instance's revision alone.
	SaveProgress(ctx context.Context, instance domain.InstanceRecord) error
}

// ReservationStore is what the job that takes reservations back reads and writes.
type ReservationStore interface {
	InstanceRows

	// ReservedInstances returns every reserved instance, without a lock, in the order of
	// their workloads' IDs.
	ReservedInstances(ctx context.Context) ([]domain.InstanceRecord, error)
}

// SchedulingStore is what workload creation and reservation read and write.
type SchedulingStore interface {
	InstanceRows
	ControlNumbers

	// EarlierWorkload returns the workload that an earlier request with the key of instance
	// made, or otherwise if there's none.
	EarlierWorkload(
		ctx context.Context, projectID string, instance workloads.Instance, otherwise error,
	) (workloads.CreatedWorkload, error)
	CreateWorkload(
		ctx context.Context,
		workload workloads.WorkloadRecord,
		instance workloads.Instance,
		imageDigest string,
	) (workloads.CreatedWorkload, error)
	ListWorkers(ctx context.Context) ([]workloads.WorkerRecord, error)
	ReadWorker(ctx context.Context, ref string) (workloads.WorkerRecord, error)
	OpenInstances(ctx context.Context, workerID string) ([]domain.InstanceRecord, error)
	// OldestWaitingInstance returns two empty IDs when the worker has no candidate.
	OldestWaitingInstance(
		ctx context.Context,
		workerID string,
		now time.Time,
	) (instanceID, workloadID string, err error)
}

// WorkerStore holds the workers that nobody has removed.
type WorkerStore interface {
	RemovalStore

	ListWorkers(ctx context.Context) ([]workloads.WorkerRecord, error)
	// ReadWorker takes a name or an ID, and fails with [workloads.ErrWorkerNotFound].
	ReadWorker(ctx context.Context, ref string) (workloads.WorkerRecord, error)
	// HeldWorkloads returns every workload that the server has on the worker with
	// this ID, because somebody may decide to lose them by this list.
	HeldWorkloads(ctx context.Context, workerID string) (workloads.Held, error)
	// SetWorkerLabels writes the labels of people, and raises the revision. It
	// fails with [workloads.ErrStale] unless the worker with this ID is at this
	// revision and not removed. One statement checks and writes.
	SetWorkerLabels(
		ctx context.Context, workerID string, revision uint64, labels map[string]string,
	) (workloads.WorkerRecord, error)
	// SetWorkerUnschedulable does the same for the mark that closes a worker.
	SetWorkerUnschedulable(
		ctx context.Context, workerID string, revision uint64, unschedulable bool,
	) (workloads.WorkerRecord, error)
}

// RemovalStore is what the removal of a worker reads and writes.
type RemovalStore interface {
	InstanceRows

	// LockWorkerRevision locks a worker inside InTx. It fails with
	// [workloads.ErrStale] like SetWorkerLabels.
	LockWorkerRevision(ctx context.Context, workerID string, revision uint64) error
	// TouchedWorkloads returns the IDs of the workloads that the removal of a
	// worker can change, in order: those that the server has on it, and those
	// with an instance on it that hasn't ended.
	TouchedWorkloads(ctx context.Context, workerID string) ([]string, error)
	// LockOpenInstance locks the instance of a locked workload that hasn't ended. It's
	// false without one.
	LockOpenInstance(ctx context.Context, workloadID string) (domain.InstanceRecord, bool, error)
	// MarkWorkerRemoved keeps the row of a locked worker and frees its name.
	MarkWorkerRemoved(ctx context.Context, workerID string, at time.Time) error
}

// ContentRecords is the database's side of stored content.
type ContentRecords interface {
	SweptRecords
	OutputRecords
	InputRecords
	PatchRecords

	// DeploymentID tells the database from every other one.
	DeploymentID(ctx context.Context) (string, error)
	BeginContent(ctx context.Context, content workloads.Content) error
	// CompleteContent makes written content available. A writer that's too late,
	// or whose content the sweep has marked, gets
	// [workloads.ErrContentNotAvailable].
	CompleteContent(ctx context.Context, id, nuid string, now time.Time) error
	// DiscardContent marks content whose write failed, for the next sweep to
	// delete. It leaves content that did become available alone.
	DiscardContent(ctx context.Context, id string, now time.Time) error
	// HoldContent keeps available content of projectID from the sweep on behalf of
	// owner. It fails with [workloads.ErrContentNotAvailable] if the content isn't
	// available anymore.
	HoldContent(ctx context.Context, projectID, contentID, owner string) error
	// ReleaseContent drops owner's hold on contentID in projectID. It does nothing
	// if owner doesn't hold it.
	ReleaseContent(ctx context.Context, projectID, contentID, owner string) error
}

// InputRecords is what sending a claimed instance's input reads.
type InputRecords interface {
	// ReadHeld is that of [ClaimStore].
	ReadHeld(ctx context.Context, claim workloads.Claim) (HeldRow, error)
	// StoredInput returns the record of an available input. It fails with
	// [workloads.ErrContentDamaged] without one.
	StoredInput(ctx context.Context, id string) (workloads.Content, error)
}

// SweptRecords is what a sweep asks of the database.
type SweptRecords interface {
	// ExpiredContent returns a page of the IDs of content that's ready to be
	// marked for deletion, after the ID of the last page. The first page comes
	// after "".
	ExpiredContent(ctx context.Context, now, unheldBefore time.Time,
		after string) ([]string, error)
	// MarkContent marks one piece of content for deletion, if it's still expired
	// once its row is held.
	MarkContent(ctx context.Context, id string, now, unheldBefore time.Time) error
	DeletingContent(ctx context.Context, after string) ([]workloads.Content, error)
	RemoveContent(ctx context.Context, id string) error
	// HasContent says whether a record names this object, by its name or its NUID.
	HasContent(ctx context.Context, objectName, nuid string) (bool, error)
}

// OutputRecords places the parts of output streams. A change of a stream locks
// the instance first, then its stream, then the content.
type OutputRecords interface {
	Transactor

	// LockInstance is that of [InstanceRows].
	LockInstance(ctx context.Context, instanceID string) (domain.InstanceRecord, error)
	// ReadWorkerRow reads a worker without a lock. A worker without a row reads
	// as removed.
	ReadWorkerRow(ctx context.Context, workerID string) (domain.WorkerRow, error)
	// OutputPart returns the stored part of a stream at the part's offset, or nil.
	OutputPart(ctx context.Context, part workloads.OutputPart) (*workloads.StoredPart, error)
	// OutputUsage counts what the part's instance takes. Only writes that still have
	// time at now count.
	OutputUsage(ctx context.Context, part workloads.OutputPart, now time.Time) (
		domain.OutputUsage, error)
	// MarkOutputMissing records that a stream of a locked instance misses something
	// for good, and so does the instance. It creates the record of a stream that has
	// none.
	MarkOutputMissing(ctx context.Context, instanceID string, stream workloads.Stream) error
	// AppendPart records a stored part with its content, and moves the end of its
	// stream behind it. It creates the record of a stream that has none.
	AppendPart(ctx context.Context, part workloads.OutputPart, contentID string) error
	// DiscardStreamContent discards everything that's still being written to a
	// stream of an instance.
	DiscardStreamContent(
		ctx context.Context, instanceID string, stream workloads.Stream, now time.Time,
	) error
	// OutputParts returns a stream of an instance in the project, with the parts that
	// have bytes of the query's range, in order, all read at one moment.
	OutputParts(ctx context.Context, query workloads.OutputQuery) (
		workloads.Output, []workloads.StoredPart, error)
}

// PatchRecords stores and looks up the workspace patch of an instance.
type PatchRecords interface {
	PatchRef(ctx context.Context, instanceID string) (*workloads.PatchRef, error)
	SavePatch(ctx context.Context, instanceID string, content workloads.Content) error
	// StoredPatch fails with [workloads.ErrWorkloadNotFound] without such an instance of
	// the project's workload, and with [workloads.ErrNoPatch] without a stored patch.
	StoredPatch(
		ctx context.Context, projectID, workloadID, instanceID string,
	) (workloads.StoredPatch, error)
}

// RecordStore reads workloads and their instances for the people and modules that ask.
type RecordStore interface {
	// GetWorkloadsByIDs returns the project's workloads with these IDs, also ones
	// that have ended. It leaves out an ID that the project doesn't have.
	GetWorkloadsByIDs(ctx context.Context, projectID string, ids []string) (
		[]workloads.WorkloadRecord, error)
	// ReadInstance is that of [StopStore].
	ReadInstance(
		ctx context.Context,
		projectID, workloadID, instanceID string,
	) (workloads.Instance, error)
}
