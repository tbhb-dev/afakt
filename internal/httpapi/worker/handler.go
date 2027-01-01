// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// ReportRoute is the pattern of the reports of workers. The server of the mux
// has to give it no time limit, because a report waits for news.
const ReportRoute = "POST /v1/worker-reports"

const (
	// bodyLimit is the most bytes of a worker's JSON message.
	bodyLimit = 64 << 10
	// outputLimit is the most bytes of one part of an output stream.
	outputLimit = 128 << 10
	// patchUploadLimit is how long a worker gets to send a workspace patch, in
	// place of the server's limit. It assumes a slow link that sends 1 Mbit/s,
	// which takes 67 seconds for the 8 MiB of [workloads.MaxPatchSize].
	patchUploadLimit = 2 * time.Minute

	outputRoute = "POST /v1/workload-instances/{id}/output"
	patchRoute  = "PUT /v1/workload-instances/{id}/patch"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the worker API needs the module of workloads, a log, " +
		"and what its callers join and prove themselves with")
)

// Workloads is what the module of workloads does for a worker.
type Workloads interface {
	// Report saves a report, and waits until there's something to answer. It
	// fails with [workloads.ErrRemoved] for a removed worker.
	Report(ctx context.Context, report workloads.Report) (workloads.Answer, error)
	Preparation(ctx context.Context, claim workloads.Claim) (
		workloads.Preparation, workloads.DiskSizes, error)
	Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error)
	ReadInput(ctx context.Context, claim workloads.Claim) ([]byte, error)
	Refuse(ctx context.Context, refusal workloads.Refusal) error
	RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error
	ConfirmEnd(ctx context.Context, report workloads.EndReport) error
	StoreOutput(ctx context.Context, part workloads.OutputPart, body io.Reader) (
		workloads.OutputAnswer, error)
	Image(ctx context.Context, claim workloads.Claim, arch string) (workloads.ImagePull, error)
	ImageFile(ctx context.Context, claim workloads.Claim, part string) (io.ReadSeekCloser, error)
}

// Patches stores the workspace patch of a claimed instance.
type Patches interface {
	// AdmitPatch fails unless the worker may send this patch. It reads no bytes
	// of the patch.
	AdmitPatch(ctx context.Context, upload workloads.PatchUpload) error
	StorePatch(ctx context.Context, upload workloads.PatchUpload, body io.Reader) error
}

// Limits returns the most bytes of the body of each route, which the server of the
// mux has to hold before a handler reads anything. A patch's body is left to its
// handler, because it gets more time only once its worker may send it.
func Limits() map[string]int64 {
	limits := make(map[string]int64)
	for pattern := range routeProofs() {
		limits[pattern] = bodyLimit
	}

	limits[outputRoute] = outputLimit
	limits[patchRoute] = httpserver.NoLimit // The module stops at workloads.MaxPatchSize.

	return limits
}

// Deps is what the handler calls.
type Deps struct {
	Workloads Workloads
	Patches   Patches
	Log       *slog.Logger
	// Join is what a caller joins and proves itself with.
	Join *Join
}

// Join is what a worker needs to join, to renew its certificate, to prove who it
// is, and to get a token for an instance that it has claimed.
type Join struct {
	Records   Records
	Authority Authority
	Proofs    Proofs
	Audit     Audit
	Instances Instances
	// WorkloadAPIOrigin is the address of the workload API, as supervisors use it.
	WorkloadAPIOrigin string
	// VouchClock gives the time at which a worker vouches for a supervisor.
	VouchClock func() time.Time
	// Now is the clock that each proof is checked by.
	Now func() time.Time
	// Version is the server's version of afakt, which a worker has to have to be
	// ready.
	Version string
}

func (j *Join) complete() bool {
	return j.Records != nil && j.Authority != nil && j.Proofs != nil && j.Audit != nil &&
		j.Now != nil && j.Version != "" &&
		j.Instances != nil && j.WorkloadAPIOrigin != "" && j.VouchClock != nil
}

// Handler serves the worker API.
type Handler struct {
	workloads Workloads
	patches   Patches
	join      *Join
	problems  problemdetails.Errors
	guard     func(http.Handler) http.Handler
}

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.Workloads == nil || deps.Patches == nil ||
		deps.Log == nil || deps.Join == nil || !deps.Join.complete() {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}
	routes := make(map[string]apiwire.Route)

	for pattern, schema := range map[string]string{
		ReportRoute:                                "WorkerReport",
		"POST /v1/workload-instances/{id}/claim":   "InstanceClaimRequest",
		"POST /v1/workload-instances/{id}/refusal": "InstanceRefusal",
		"POST /v1/workload-instances/{id}/outcome": "InstanceOutcomeReport",
		"POST /v1/workload-instances/{id}/end":     "InstanceEndReport",
		"POST /v1/workload-instances/{id}/image":   "InstanceImageRequest",
		joinRoute:                                  "JoinRequest",
		renewalRoute:                               "RenewalRequest",
		reissueRoute:                               "ReissueRequest",
	} {
		routes[pattern] = apiwire.Route{
			Schema: "worker/v1/schemas/" + schema + ".yaml", Limit: bodyLimit, Refusal: nil,
		}
	}

	guard, err := apiwire.Guard(api.Schemas, routes, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the worker API: %w", err)
	}

	return &Handler{
		workloads: deps.Workloads, patches: deps.Patches,
		join: deps.Join, problems: problems, guard: guard,
	}, nil
}

// RegisterHTTP adds the routes to mux. The server of the mux has to ask
// [Handler.Caller] about each request, because no route checks who calls, and to
// hold the [Limits].
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(
		h,
		[]StrictMiddlewareFunc{h.prove},
		StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  h.problems.Request,
			ResponseErrorHandlerFunc: h.problems.Response,
		},
	)

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux,
		Middlewares:      []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}
