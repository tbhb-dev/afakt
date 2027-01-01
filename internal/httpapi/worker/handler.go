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
	sdk "go.tbhb.dev/afakt/sdk/go/worker"
)

// ReportRoute is the pattern of the reports of workers. The server of the mux
// has to give it no time limit, because a report waits for news.
const ReportRoute = "POST /v1/worker-reports"

const (
	// bodyLimit is the most bytes of a worker's JSON message.
	bodyLimit = 64 << 10
	// outputLimit is the most bytes of one part of an output stream.
	outputLimit = 128 << 10
	// patchLimit is the most bytes of an instance's workspace patch.
	patchLimit = workloads.MaxPatchSize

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
	// AdmitPatch says whether the worker may send this patch, before anything reads
	// it. It fails as StorePatch does.
	AdmitPatch(ctx context.Context, upload workloads.PatchUpload) error
	StorePatch(ctx context.Context, upload workloads.PatchUpload, body io.Reader) error
}

// endReport is the end of a claimed instance as its worker reports it. The route's schema
// has already refused a patch failure that the API doesn't list.
func endReport(
	claim workloads.Claim, result workloads.Result, body *sdk.InstanceEndReport,
) workloads.EndReport {
	report := workloads.EndReport{Claim: claim, Result: result, CreationMarker: body.CreationMarker}
	if body.PatchFailure != nil {
		report.PatchFailure = workloads.PatchFailure(apiwire.Reason(string(*body.PatchFailure)))
	}

	return report
}

// Limits returns the most bytes of the body of each route, which the server of the
// mux has to hold before a handler reads anything.
func Limits() map[string]int64 {
	limits := make(map[string]int64)
	for pattern := range routeProofs() {
		limits[pattern] = bodyLimit
	}

	limits[outputRoute] = outputLimit
	// The server reads a limited body before the handler runs, so before the handler
	// can give a patch more time. The handler holds the limit itself.
	limits[patchRoute] = httpserver.NoLimit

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
