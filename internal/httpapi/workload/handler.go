// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workload"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the workload API needs the claims of workloads, and a log")
)

// Claims is what the module of workloads says about a claimed instance.
type Claims interface {
	// Credentials returns the credentials of the claimed instance's workload.
	Credentials(ctx context.Context, claim workloads.Claim) ([]workloads.Credential, error)
	// RecordWorkspace keeps what the workspace of the claimed instance's workload
	// started with. The first answer stays.
	RecordWorkspace(
		ctx context.Context, claim workloads.Claim, status workloads.WorkspaceStatus,
	) error
}

// Deps is what the handler calls.
type Deps struct {
	Claims Claims
	Log    *slog.Logger
}

// Handler serves the API that the host's side of a workload calls.
type Handler struct {
	claims Claims
	log    *slog.Logger
}

// New returns the handler.
func New(d Deps) (*Handler, error) {
	if d.Claims == nil || d.Log == nil {
		return nil, errIncomplete
	}

	return &Handler{claims: d.Claims, log: d.Log}, nil
}

// RegisterHTTP adds the routes to mux. No route checks who calls, so the server of mux
// has to refuse every caller but a workload's supervisor or proxy.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	// Each error of the generated code can quote the request or the answer, so none of
	// them goes into an answer or the log.
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.undecoded,
		ResponseErrorHandlerFunc: h.unsent,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: h.undecoded,
	})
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
		Body: api.Error{
			Title: http.StatusText(why.status), Status: why.status, Code: why.code,
			Detail: why.detail, TraceID: traceID, Errors: nil,
		},
	}
}
