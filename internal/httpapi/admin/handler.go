// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	// joinLimit is how long a join can take: as long as a token lives, and a minute more.
	joinLimit  = 6 * time.Minute
	answerTime = 10 * time.Second // For the answer, after a join that took that long.
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errDeps = errors.New("the handler of the administration API needs a log and a worker")
)

// Worker is what the worker's program does for its own computer.
type Worker interface {
	// Server returns the server that the worker has joined, and false without one.
	Server(ctx context.Context) (workloads.WorkerServer, bool, error)
	// Join joins the server of join under name, and returns once it has. ctx doesn't end
	// when the caller of the API goes away. It fails with a
	// [workloads.WorkerHasServerError], a [workloads.WorkerTokenUsedError],
	// [workloads.ErrWorkerWrongServer], [workloads.ErrWorkerTokenEnded],
	// [workloads.ErrNameInUse], [workloads.ErrWorkerKeychain],
	// [workloads.ErrWorkerNoKeyStore], or [workloads.ErrWorkerServerAway].
	Join(
		ctx context.Context,
		join workloads.JoinString,
		name string,
	) (workloads.WorkerServer, error)
	// Leave forgets the server, and with newKey the lasting key too. Without a server, it
	// has only the key to forget.
	Leave(ctx context.Context, newKey bool) error
}

// Deps is what the program passes to the handler.
type Deps struct {
	Log    *slog.Logger
	Worker Worker
}

// Handler answers the operations of the administration API.
type Handler struct {
	worker   Worker
	problems problemdetails.Errors
}

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.Worker == nil {
		return nil, errDeps
	}

	return &Handler{worker: deps.Worker, problems: problemdetails.Errors{Log: deps.Log}}, nil
}

// RegisterHTTP adds the routes to mux. They answer only a caller that the server of mux
// knows, which has to be the program's own user on its Unix socket.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.fail,
	})

	routes := map[string]apiroute.Route{
		"POST /api/v1/admin/join":  {Check: checkJoin, Limit: joinLimit, Answer: answerTime},
		"POST /api/v1/admin/leave": {Check: checkLeave, Limit: 0, Answer: 0},
	}

	HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL:          "",
		Middlewares:      nil,
		BaseRouter:       apiroute.Mux{ServeMux: mux, Problems: h.problems, Routes: routes},
		ErrorHandlerFunc: h.problems.Request,
	})
}
