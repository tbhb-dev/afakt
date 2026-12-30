// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// The answer to a view gets this long once the wait for the secret is over.
const viewAnswer = 10 * time.Second

var errDeps = errors.New("the handler of the group models needs a log, the LLM profiles, " +
	"and a project")

// Deps is what the program passes to the handler.
type Deps struct {
	Log      *slog.Logger
	Profiles models.ProfileManager
	// ProjectID is the project whose LLM profiles the routes manage.
	ProjectID string
}

// Handler answers the operations of the group models.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
	server   ServerInterface
}

var _ StrictServerInterface = (*Handler)(nil)

// New returns the handler of the group models.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.Profiles == nil || deps.ProjectID == "" {
		return nil, errDeps
	}

	handler := &Handler{deps: deps, problems: problemdetails.Errors{Log: deps.Log}, server: nil}
	handler.server = NewStrictHandlerWithOptions(handler, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  handler.problems.Request,
		ResponseErrorHandlerFunc: handler.fail,
	})

	return handler, nil
}

// RegisterHTTP adds the routes of the group to mux. They answer only a caller that the
// server of mux knows.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	const (
		profiles = "/api/v1/models/llm-profiles"
		profile  = profiles + "/{ref}"
	)

	checked := func(check func(http.ResponseWriter, *http.Request) error) apiroute.Route {
		return apiroute.Route{Check: check, Limit: 0, Answer: 0}
	}

	HandlerWithOptions(h.server, StdHTTPServerOptions{
		BaseURL:     "",
		Middlewares: nil,
		BaseRouter: apiroute.Mux{
			ServeMux: mux,
			Problems: h.problems,
			Routes: map[string]apiroute.Route{
				"GET " + profiles:  checked(checkFilter),
				"POST " + profiles: checked(checkNewProfile),
				// A view can wait for a person at a prompt.
				"GET " + profile:    {Check: nil, Limit: models.LoadLimit, Answer: viewAnswer},
				"PATCH " + profile:  checked(checkUpdate),
				"DELETE " + profile: checked(checkDelete),
			},
		},
		ErrorHandlerFunc: h.problems.Request,
	})
}
