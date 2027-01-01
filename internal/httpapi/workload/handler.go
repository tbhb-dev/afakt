// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	sdk "go.tbhb.dev/afakt/sdk/go/workload"
)

// bodyLimit is the most bytes of a message of the workload API.
const bodyLimit = 64 << 10

// The patterns of the two routes about a claimed instance.
const (
	credentialsRoute = "GET /v1/workload-instances/{id}/credentials"
	workspaceRoute   = "POST /v1/workload-instances/{id}/workspace"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New(
		"the workload API needs a log, and either the claims of workloads or what its tokens need",
	)
)

// Claims is what the module of workloads says about a claimed instance.
type Claims interface {
	// ClaimCredentials returns the credentials of the claimed instance's workload.
	ClaimCredentials(ctx context.Context, claim workloads.Claim) ([]workloads.Credential, error)
	// ClaimRecordWorkspace keeps what the workspace of the claimed instance's
	// workload started with. The first answer stays.
	ClaimRecordWorkspace(
		ctx context.Context, claim workloads.Claim, status workloads.WorkspaceStatus,
	) error
}

// Deps is what the handler calls.
type Deps struct {
	Claims Claims
	Log    *slog.Logger
	// API is what the workload API needs. A handler has either it or Claims,
	// because each caller has one way at any time.
	API *API //exhaustruct:optional
}

// Handler serves the API that the host's side of a workload calls.
type Handler struct {
	claims   Claims
	api      *API
	log      *slog.Logger
	problems problemdetails.Errors
	guard    func(http.Handler) http.Handler
}

// New returns the handler.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.API == nil && deps.Claims == nil ||
		deps.API != nil && !deps.API.complete() {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		renewRoute: {
			Schema: "workload/v1/schemas/TokenRequest.yaml", Limit: bodyLimit, Refusal: nil,
		},
		workspaceRoute: {
			Schema: "workload/v1/schemas/InstanceWorkspace.yaml", Limit: bodyLimit,
			Refusal: nil,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the workload API: %w", err)
	}

	return &Handler{
		claims: deps.Claims, api: deps.API, log: deps.Log, problems: problems, guard: guard,
	}, nil
}

// RegisterHTTP adds the routes to mux: with an [API] those of [Routes], and
// otherwise the two about a claimed instance, for its credentials and its
// workspace. The server of a mux with the routes of the workload API has to ask
// [Handler.Caller] about each request. The two about a claimed instance check no
// caller, so the server of their mux has to refuse every caller but a workload's
// supervisor or proxy.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	// Each error of the generated code can quote the request or the answer, so none of
	// them goes into an answer or the log.
	options := StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.undecoded,
		ResponseErrorHandlerFunc: h.unsent,
	}
	undecoded := h.undecoded

	if h.api != nil {
		options.RequestErrorHandlerFunc = h.problems.Request
		options.ResponseErrorHandlerFunc = h.problems.Response
		undecoded = h.problems.Request
	}

	// The server passes no Models yet, so it has no route for models.
	if h.api != nil && h.api.Models != nil {
		mux.HandleFunc(ModelRoute, h.serveModel)
	}

	routes := apiwire.Routes{ServeMux: mux, Keep: h.keeps}
	_ = HandlerWithOptions(NewStrictHandlerWithOptions(h, nil, options), StdHTTPServerOptions{
		BaseURL: "", BaseRouter: routes, Middlewares: []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: undecoded,
	})
}

// keeps says whether this handler's mux takes a route.
func (h *Handler) keeps(pattern string) bool {
	if h.api == nil {
		return pattern == credentialsRoute || pattern == workspaceRoute
	}

	_, listed := Routes()[pattern]

	return listed
}

// undecoded answers a request whose parameters or body don't decode. The answer
// of each route has the same form.
func (h *Handler) undecoded(writer http.ResponseWriter, request *http.Request, _ error) {
	var none workloads.Claim

	answer := h.refuse(request.Context(), none, invalidRequest())

	err := answer.VisitGetInstanceCredentialsResponse(writer)
	if err != nil {
		h.unsent(writer, request, err)
	}
}

// unsent notes an answer that didn't reach its caller. It writes nothing, because a part
// of the answer can be on its way.
func (h *Handler) unsent(_ http.ResponseWriter, request *http.Request, _ error) {
	h.log.DebugContext(request.Context(), "a supervisor didn't get its answer")
}

// problem is why the server refuses a request.
type problem struct {
	status       int
	code, detail string
	// cause is what failed in the server, which the log gets and no caller does.
	cause error
}

func invalidRequest() problem {
	return problem{
		http.StatusBadRequest, "InvalidRequest", "invalid request about an instance", nil,
	}
}

// refuse logs a refusal and returns its answer. The claim is empty for a request that
// doesn't decode.
func (h *Handler) refuse(
	ctx context.Context, claim workloads.Claim, why problem,
) GetInstanceCredentialsdefaultApplicationProblemPlusJSONResponse {
	var trace [16]byte

	_, _ = rand.Read(trace[:]) // It never fails.

	traceID := hex.EncodeToString(trace[:])

	attrs := []any{
		"code",
		why.code,
		"instance",
		claim.InstanceID,
		"worker_id",
		claim.WorkerID,
		"trace_id",
		traceID,
	}
	if why.cause != nil {
		attrs = append(attrs, "error", why.cause)
	}

	h.log.WarnContext(ctx, "refused a supervisor's request about an instance", attrs...)

	return GetInstanceCredentialsdefaultApplicationProblemPlusJSONResponse{
		StatusCode: why.status,
		Body: sdk.Error{
			Title: http.StatusText(why.status), Status: why.status, Code: why.code,
			Detail: why.detail, TraceID: traceID, Errors: nil,
		},
	}
}
