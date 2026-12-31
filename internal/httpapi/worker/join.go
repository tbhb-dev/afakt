// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

var (
	// ErrTokenUsed means that a worker with another lasting key has used the join
	// token.
	ErrTokenUsed = errors.New("worker token used")
	// ErrTokenRefused means that no worker can join with this token: somebody
	// deleted it, or the server has no record of it.
	ErrTokenRefused = errors.New("worker token refused")
)

// Joining is what a join asks the records for, after its proofs.
type Joining struct {
	TokenID string
	// LastingKey is the public half of the worker's lasting key, in PKIX form.
	LastingKey []byte
	Name       string
	// What the worker says about itself, as in a report.
	Version, OS, Architecture, Hypervisor string
	// Address is the caller's IP address, for the audit record.
	Address string
}

// Records is what the records of workers do for the routes to join.
type Records interface {
	// Join uses the token up and creates the worker, in one transaction with the
	// join's audit record. A join again with the same token and lasting key
	// returns the same worker. It fails with [ErrTokenUsed], [ErrTokenRefused],
	// [workloads.ErrNameInUse], which leaves the token unused, or
	// [workloads.ErrRemoved].
	Join(ctx context.Context, joining Joining) (workloads.WorkerRecord, error)
	// Worker returns a worker. It fails with [workloads.ErrRemoved] for a removed
	// one, and with [workloads.ErrWorkerNotFound] for one that it never had.
	Worker(ctx context.Context, id string) (workloads.WorkerRecord, error)
	// LastingKey returns a worker's public key in PKIX form, also of a removed
	// one, so that a statement's signature is checked before anything says that
	// somebody removed the worker. It fails with [workloads.ErrWorkerNotFound]
	// for one that it never had.
	LastingKey(ctx context.Context, id string) ([]byte, error)
}

// Authority is what the authority does for the routes to join.
type Authority interface {
	// WorkerCertificate signs a certificate with the ID of this worker for the
	// public key of the request, which is in PEM. It takes nothing else from the
	// request, and fails with [identity.ErrRequest] for one that it refuses. The
	// issuer of the module of identity has this method.
	WorkerCertificate(
		ctx context.Context, workerID string, request secrets.Bytes,
	) (*x509.Certificate, error)
	// TrustBundle returns the current trust bundle in the SPIFFE format.
	TrustBundle(ctx context.Context) ([]byte, error)
}

// JoinWorker creates the worker of a join token, and signs its certificate.
func (h *Handler) JoinWorker(
	ctx context.Context, _ JoinWorkerRequestObject,
) (JoinWorkerResponseObject, error) {
	who, ok := ctx.Value(provenKey{}).(proven)
	if !ok {
		return nil, errNotProven
	}

	record, err := h.join.Records.Join(ctx, who.joining)
	if err != nil {
		answer := recordFailure(err, invalidToken())
		h.record(ctx, joinRoute, who.address, answer)

		return nil, answer
	}

	certificate, bundle, err := h.issue(ctx, record.ID, who.request)
	if err != nil {
		return nil, err
	}

	return JoinWorker201JSONResponse{
		Worker: h.workerOf(record), Certificate: inPEM(certificate), TrustBundle: bundle,
	}, nil
}

// RenewWorkerCertificate signs a new certificate for the worker of the proof.
func (h *Handler) RenewWorkerCertificate(
	ctx context.Context, _ RenewWorkerCertificateRequestObject,
) (RenewWorkerCertificateResponseObject, error) {
	who, ok := ctx.Value(provenKey{}).(proven)
	if !ok {
		return nil, errNotProven
	}

	certificate, bundle, err := h.issue(ctx, who.workerID, who.request)
	if err != nil {
		return nil, err
	}

	// A use of the lasting key has its record before the certificate leaves.
	if who.byKey {
		err = h.join.Audit.Issued(ctx, who.workerID, certificate, who.address)
		if err != nil {
			unrecorded := problemdetails.New(http.StatusServiceUnavailable, "AuditUnavailable",
				"the server can't write its audit record for now: send the same request again")

			return nil, fmt.Errorf("%w: %w", unrecorded, err)
		}
	}

	return RenewWorkerCertificate200JSONResponse{
		Certificate: inPEM(certificate), TrustBundle: bundle,
	}, nil
}

// GetWhoami shows the worker of the certificate.
func (h *Handler) GetWhoami(
	ctx context.Context, _ GetWhoamiRequestObject,
) (GetWhoamiResponseObject, error) {
	who, ok := ctx.Value(provenKey{}).(proven)
	if !ok {
		return nil, errNotProven
	}

	return GetWhoami200JSONResponse(h.workerOf(who.worker)), nil
}

// issue has the authority sign a certificate for a worker. A failure asks the
// worker to send the same request again.
func (h *Handler) issue(
	ctx context.Context, workerID string, request secrets.Bytes,
) (*x509.Certificate, api.TrustBundle, error) {
	var bundle []byte

	certificate, err := h.join.Authority.WorkerCertificate(ctx, workerID, request)
	if err == nil {
		bundle, err = h.join.Authority.TrustBundle(ctx)
	}

	switch {
	case errors.Is(err, identity.ErrRequest):
		return nil, nil, invalid()
	case err != nil:
		unsigned := problemdetails.New(http.StatusServiceUnavailable, "SigningFailed",
			"the server has no certificate for now: send the same request again")

		return nil, nil, fmt.Errorf("%w: %w", unsigned, err)
	}

	return certificate, bundle, nil
}

func inPEM(certificate *x509.Certificate) string {
	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: certificate.Raw}

	return string(pem.EncodeToMemory(block))
}

// recordFailure answers an error of the records. unknown is the answer for a
// worker or a token that they don't have. The answers that refuse a proof have
// their audit record.
func recordFailure(err, unknown error) error {
	switch {
	case errors.Is(err, workloads.ErrRemoved):
		return refuse(problemdetails.New(http.StatusForbidden, "WorkerRemoved",
			"somebody removed this worker"), "worker-removed")
	case errors.Is(err, workloads.ErrWorkerNotFound):
		return refuse(unknown, "unknown-worker")
	case errors.Is(err, ErrTokenRefused):
		return refuse(unknown, "token-refused")
	case errors.Is(err, ErrTokenUsed):
		return refuse(problemdetails.New(http.StatusUnauthorized, "WorkerTokenUsed",
			"a worker with another lasting key has used this token"), "token-used")
	default:
		return failure(err, "")
	}
}

// workerOf is a worker as the API shows it. A worker that has just joined has
// reported nothing yet.
func (h *Handler) workerOf(record workloads.WorkerRecord) api.Worker {
	var worker api.Worker

	worker.Id, worker.Name = record.ID, record.Name
	worker.Labels, worker.Spec.Unschedulable = record.Labels(), record.Unschedulable

	status := &worker.Status
	status.Version = record.Version
	status.Capacity.Cpus, status.Capacity.Workloads = record.Capacity.CPUs, record.Capacity.Workloads
	status.Capacity.Memory = bytesize.FormatBytes(record.Capacity.MemoryBytes)
	status.Allocatable.Cpus = record.Allocatable.CPUs
	status.Allocatable.Workloads = record.Allocatable.Workloads
	status.Allocatable.Memory = bytesize.FormatBytes(record.Allocatable.MemoryBytes)
	status.WorkloadOverhead.Memory = bytesize.FormatBytes(record.OverheadMemoryBytes)

	if !record.ReportedAt.IsZero() {
		status.ReportedAt = record.ReportedAt.UTC().Format(time.RFC3339Nano)
	}

	// The module writes true, false and unknown, and the API with a capital.
	condition := record.ConditionAt(h.join.Now(), h.join.Version)
	ready := workers.WorkerConditionStatus(apiwire.Code(condition.Status))
	status.Conditions = []api.WorkerCondition{{
		Type: workers.WorkerConditionTypeReady, Status: ready, Reason: optional(condition.Reason),
	}}

	return worker
}
