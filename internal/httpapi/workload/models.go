// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The route for model requests. It isn't in the OpenAPI document of the workload
// API, because its body is a whole request of a harness, and its answer is the
// provider's.

package workload

import (
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// ModelRoute is the pattern of the route for model requests. It takes a body of any
// size, and reads and answers without a time limit, so the server of the mux has to
// set both for it.
const ModelRoute = "POST /v1/llm/requests"

// Models answers model requests.
type Models interface {
	// ServeModelRequest answers the request of a harness through the LLM profile,
	// for a workload. The handler vouches for both.
	ServeModelRequest(
		writer http.ResponseWriter, request *http.Request, workloadID, profile string,
	)
	// RefuseModelRequest answers a request that gets no model, in the form that a
	// harness reads.
	RefuseModelRequest(writer http.ResponseWriter, status int, code, message string)
}

// serveModel passes a model request on. The workload comes from the token, and the
// profile from the record of its instance, so nothing reads either from the request.
func (h *Handler) serveModel(writer http.ResponseWriter, request *http.Request) {
	caller, _ := httpserver.CallerFrom(request.Context())

	who, proven := caller.Detail.(instance)
	if !proven {
		h.problems.Response(writer, request, errNotProven)

		return
	}

	// Such an instance gets no token for models.
	if who.profile == "" {
		h.api.Models.RefuseModelRequest(writer, http.StatusForbidden, "profile-missing",
			"the workload's instance started without an LLM profile")

		return
	}

	h.api.Models.ServeModelRequest(writer, request, caller.ID, who.profile)
}

// modelRefusalError is a refusal of the caller of the route for models. It writes its
// own answer, with the header that marks it as the server's, so that the proxy can
// tell it from a provider's.
type modelRefusalError struct {
	problem *problemdetails.Error
	models  Models
	code    string
}

// Error returns the problem's code and detail, neither of which has the token.
func (r modelRefusalError) Error() string { return r.problem.Error() }

// ServeHTTP writes the refusal.
func (r modelRefusalError) ServeHTTP(writer http.ResponseWriter, _ *http.Request) {
	r.models.RefuseModelRequest(writer, r.problem.Status, r.code, r.problem.Message)
}

// asModelRefusal gives a 401 or a 403 the form of the route for models. A failure of
// the server stays as it is, so that its cause reaches the log.
func (h *Handler) asModelRefusal(err error) error {
	refused, ok := errors.AsType[*problemdetails.Error](err)
	if !ok {
		return err
	}

	switch refused.Status {
	case http.StatusUnauthorized:
		return modelRefusalError{problem: refused, models: h.api.Models, code: "token-invalid"}
	case http.StatusForbidden:
		return modelRefusalError{
			problem: refused,
			models:  h.api.Models,
			code:    "instance-not-current",
		}
	default:
		return err
	}
}
