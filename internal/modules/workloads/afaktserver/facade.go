// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

// What the handlers of the workloads and worker APIs call.

import (
	"context"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// reportHold is how long a report waits for something to tell the worker. It's
// well below [workloads.Silence], after which a worker counts as silent.
const reportHold = 10 * time.Second

// CreateWorkload records a workload of the server's project with its first instance,
// and offers it to a worker. It refuses the private image with a [workloads.RefusedImageError]
// if the server can't download it, or if no worker's processor has a build of it. It also
// returns the weaker isolation level that a worker has reported, or nothing.
func (m *Module) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest,
) (workloads.WorkloadRecord, string, error) {
	request.ProjectID = m.project

	var created workloads.CreatedWorkload

	err := m.checkImages(ctx, request.Spec.Containers)
	if err != nil {
		created, err = m.reports.EarlierWorkload(ctx, request, err)
	} else {
		created, err = m.reports.CreateWorkload(ctx, request)
	}

	if created.WorkloadID == "" {
		return workloads.WorkloadRecord{}, "", err
	}

	m.noteUnreserved(ctx, created.WorkloadID, err)

	record, err := m.GetWorkload(ctx, created.WorkloadID)

	return record, created.WeakerIsolation, err
}

// checkImages checks each private image of a new workload, before anything records it.
func (m *Module) checkImages(ctx context.Context, containers []workloads.JobContainer) error {
	for _, container := range containers {
		digest, pinned := workloads.ImageDigest(container.Image)
		if _, private := domain.PrivateReference(container.Image); !private || !pinned {
			continue
		}

		processors, err := m.reports.Processors(ctx)
		if err != nil {
			return err
		}

		err = m.images.Check(ctx, digest, processors)

		switch {
		case err == nil:
		case ctx.Err() != nil:
			return err
		default:
			// The error has only fixed words.
			m.log.WarnContext(ctx, "no workload from the private image",
				"image", digest, "reason", err)

			return &workloads.RefusedImageError{Image: container.Image, Cause: err}
		}
	}

	return nil
}

// noteUnreserved logs why a new workload has no worker yet. The workload exists,
// and a later report reserves it, so the log is enough.
func (m *Module) noteUnreserved(ctx context.Context, workloadID string, err error) {
	if err == nil {
		return
	}

	m.log.WarnContext(ctx, "created a workload, and couldn't reserve a worker for it",
		"workload", workloadID, "error", err)
}

// GetWorkload returns a workload of the server's project.
func (m *Module) GetWorkload(ctx context.Context, id string) (workloads.WorkloadRecord, error) {
	return m.records.GetWorkload(ctx, m.project, id)
}

// ListWorkloads lists saved workloads of the server's project.
func (m *Module) ListWorkloads(
	ctx context.Context, after string, limit int,
) (workloads.WorkloadPage, error) {
	return app.ListWorkloads(ctx, m.lister, m.project, after, limit)
}

// GetInstance returns one instance of a workload.
func (m *Module) GetInstance(
	ctx context.Context, workloadID, instanceID string,
) (workloads.Instance, error) {
	return m.records.GetInstance(ctx, m.project, workloadID, instanceID)
}

// StopInstance asks an instance to stop, with grace between TERM and KILL.
func (m *Module) StopInstance(
	ctx context.Context, workloadID, instanceID string, grace time.Duration,
) error {
	return m.reports.StopInstance(ctx, m.project, workloadID, instanceID, grace)
}

// ReadOutput returns the stored bytes of one output stream of an instance.
func (m *Module) ReadOutput(
	ctx context.Context, query workloads.OutputQuery,
) (workloads.OutputSlice, error) {
	query.ProjectID = m.project

	return m.content.ReadOutput(ctx, query)
}

// Report saves a worker's report, and waits until there's something to tell the
// worker, for at most [reportHold]. It fails with [workloads.ErrRemoved] for a
// removed worker.
func (m *Module) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
	holding, cancel := context.WithTimeout(ctx, reportHold)
	defer cancel()

	answered := make(chan struct{})
	defer close(answered)

	go func() {
		select {
		case <-m.stopped:
			cancel()
		case <-answered:
		}
	}()

	wait, err := m.reports.Report(holding, report)
	if err != nil {
		return workloads.Answer{}, err
	}

	if wait() {
		return workloads.Answer{}, workloads.ErrRemoved
	}

	return m.reports.Answer(ctx, report)
}

// Preparation returns what a worker needs to prepare an instance, and the sizes of
// its writable disks.
func (m *Module) Preparation(
	ctx context.Context, claim workloads.Claim,
) (workloads.Preparation, workloads.DiskSizes, error) {
	preparation, err := m.claims.Preparation(ctx, claim)

	return preparation, workloads.DefaultDiskSizes(), err
}

// Claim gives a reserved instance to its worker.
func (m *Module) Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error) {
	return m.claims.Claim(ctx, claim)
}

// Refuse takes a worker's word that it doesn't take a reserved instance.
func (m *Module) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	return m.claims.Refuse(ctx, refusal)
}

// RecordOutcome stores how the main process of a claimed instance ended.
func (m *Module) RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error {
	return m.claims.RecordOutcome(ctx, report)
}

// ConfirmEnd ends a claimed instance whose virtual machine is gone.
func (m *Module) ConfirmEnd(ctx context.Context, report workloads.EndReport) error {
	return m.claims.ConfirmEnd(ctx, report)
}

// StoreInput stores an input of a workload of the server's project, and returns
// a reference to it.
func (m *Module) StoreInput(
	ctx context.Context, size int64, digest string, body io.Reader,
) (workloads.ContentRef, error) {
	return m.content.StoreInput(ctx, size, digest, body)
}

// ReadInput returns the input of a claimed instance for its worker.
func (m *Module) ReadInput(ctx context.Context, claim workloads.Claim) ([]byte, error) {
	return m.content.ReadInput(ctx, claim)
}

// StoreOutput stores one part of an output stream of a claimed instance.
func (m *Module) StoreOutput(
	ctx context.Context, part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	return m.content.StoreOutput(ctx, part, body)
}

// AdmitPatch says whether a worker may send a patch, before its bytes arrive.
func (m *Module) AdmitPatch(ctx context.Context, upload workloads.PatchUpload) error {
	return m.content.AdmitPatch(ctx, upload)
}

// StorePatch stores the workspace patch of a claimed instance.
func (m *Module) StorePatch(
	ctx context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	return m.content.StorePatch(ctx, upload, body)
}

// ReadPatch returns the stored workspace patch of an instance, see
// [app.ContentService.ReadPatch].
func (m *Module) ReadPatch(ctx context.Context, workloadID, instanceID string) ([]byte, error) {
	return m.content.ReadPatch(ctx, workloadID, instanceID)
}

// HoldContent keeps stored content of the server's project from the sweep on
// behalf of owner, until owner releases it. It fails with
// [workloads.ErrContentNotAvailable] if the content isn't available anymore.
func (m *Module) HoldContent(ctx context.Context, contentID, owner string) error {
	return m.content.HoldContent(ctx, contentID, owner)
}

// ReleaseContent drops owner's hold on stored content. It does nothing if owner
// doesn't hold it.
func (m *Module) ReleaseContent(ctx context.Context, contentID, owner string) error {
	return m.content.ReleaseContent(ctx, contentID, owner)
}
