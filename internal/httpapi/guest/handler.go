// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/safego"
)

const (
	// maxRequest is the most bytes of a request's JSON.
	maxRequest = 64 << 10
	// maxAnswer is the most bytes of an answer's JSON, which the host takes.
	maxAnswer = 64 << 10
	// maxText is the most bytes of an error's text that the host gets.
	maxText = 2048
	// statusCanceled answers a call that the host canceled.
	statusCanceled = 499
)

var (
	errNoOperations = errors.New("guest API: no operations of the guest")
	errSize         = errors.New("the answer is too large")
)

// Machine is what the host asks of the guest as a whole.
type Machine interface {
	// Hello hears that the host is there.
	Hello(ctx context.Context) error
	Health(ctx context.Context) (workloads.GuestHealth, error)
	SetClock(ctx context.Context, now time.Time) error
	// Shutdown ends the containers and saves the disks, which it names. It goes on to its end.
	Shutdown(ctx context.Context, grace time.Duration) ([]string, error)
}

// Containers are the guest's operations on containers.
type Containers interface {
	// CreateContainer creates a container, and starts nothing. It returns the limits that it applied.
	CreateContainer(
		ctx context.Context,
		container workloads.GuestContainer,
	) (workloads.GuestSecurity, error)
	// StartContainer reports false if the same request had started it already.
	StartContainer(ctx context.Context, start workloads.GuestStart) (bool, error)
	// ContainerExit finds the container, and returns what waits for the end of its first process.
	ContainerExit(ctx context.Context, name string) (workloads.GuestExitWaiter, error)
	SignalContainer(ctx context.Context, name string, signal workloads.GuestSignal) error
}

// Tasks are the guest's operations on commands and main processes.
type Tasks interface {
	// Exec starts a command, and reports false if the same request had started it already. Keep its output
	// from the start, because the host asks for it after the answer.
	Exec(ctx context.Context, command workloads.GuestCommand) (bool, error)
	// Task is the command or main process with this id, and its output from offset on, counted across both
	// outputs. Without output, a caller passes a negative offset.
	Task(ctx context.Context, id string, offset int64) (workloads.GuestTask, error)
	SignalTask(ctx context.Context, id string, signal workloads.GuestSignal) error
	// Cancel hears of each call that the host has canceled, also after its answer, so that the command of a
	// canceled exec never starts or ends. It returns at once.
	Cancel(id string)
}

// Connections are the connections of the guest's programs to the network.
type Connections interface {
	// NextConnection waits for a connection that a program has made, and that no caller has had yet.
	NextConnection(ctx context.Context) (workloads.GuestConnection, error)
	// Connection is the open one with this id.
	Connection(ctx context.Context, id string) (workloads.GuestLink, error)
	// CloseConnection refuses or ends the one with this id, which unblocks its reads and writes. Without one, it
	// does nothing.
	CloseConnection(id string)
}

// Lookups are the name lookups of the guest's programs, which the host answers.
type Lookups interface {
	// NextLookup waits for a query, a whole DNS message, that no caller has had yet.
	NextLookup(ctx context.Context) ([]byte, error)
	// AnswerLookup hands the host's answer to the query with its ID. Without one, it does nothing. It takes
	// ownership of answer.
	AnswerLookup(answer []byte)
}

// Workspace are the guest's operations on the workspace.
type Workspace interface {
	// Hydrate puts the files into the workspace before the first container, and
	// says what it started with. On a workspace that has them, it changes nothing.
	Hydrate(ctx context.Context, request workloads.GuestHydration) (
		workloads.WorkspaceStatus, error)
	// Diff writes a patch from the commit to patch, and returns only once it has deleted its files, also after
	// its context ends.
	Diff(ctx context.Context, from string, patch io.Writer) (workloads.GuestDiff, error)
}

// Operations is what the guest does for its host. Each function returns once its context ends.
type Operations interface {
	Machine
	Containers
	Tasks
	Connections
	Lookups
	Workspace
}

// Deps is what a Handler calls.
type Deps struct{ Guest Operations }

// Handler serves the guest's API. One Handler serves one connection.
type Handler struct {
	guest Operations

	off      chan error // why a shutdown that was answered failed, or nil
	stopping sync.WaitGroup

	mu        sync.Mutex
	closing   bool // a shutdown arrived
	calls     int
	health    int
	open      map[string]context.CancelCauseFunc // the calls that the host can cancel
	transfers map[string]transfer
}

// New returns a handler of the guest's API.
func New(deps Deps) (*Handler, error) {
	if deps.Guest == nil {
		return nil, errNoOperations
	}

	handler := new(Handler)
	handler.guest, handler.off = deps.Guest, make(chan error, 1)
	handler.open = map[string]context.CancelCauseFunc{}
	handler.transfers = map[string]transfer{}

	return handler, nil
}

// RegisterHTTP adds the guest's API to mux.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	HandlerWithOptions(h, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: []MiddlewareFunc{guard},
		ErrorHandlerFunc: func(writer http.ResponseWriter, _ *http.Request, err error) {
			fail(writer, invalid(err))
		},
	})
}

// guard keeps a panic's value, which can hold a secret, out of the log that net/http writes.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := request.Context()

		defer func() {
			value := recover()
			if value == nil {
				return
			}

			aborted, found := value.(error)
			if !found || !errors.Is(aborted, http.ErrAbortHandler) {
				logPanic(ctx, value)
			}

			panic(http.ErrAbortHandler)
		}()

		next.ServeHTTP(writer, request)
	})
}

func logPanic(ctx context.Context, value any) {
	slog.ErrorContext(
		ctx,
		"call panicked",
		"type",
		fmt.Sprintf("%T", value),
		"place",
		safego.Place(),
	)
}

func failure(kind workloads.GuestErrorKind, reason string, err error) error {
	return &workloads.GuestError{Kind: kind, Reason: reason, Err: err}
}

// invalid is a request that the guest refuses.
func invalid(err error) error { return failure(workloads.GuestInvalid, "invalid_params", err) }

// decode reads the JSON of a request into value.
func decode(writer http.ResponseWriter, request *http.Request, value any) error {
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxRequest))
	if err == nil {
		err = json.Unmarshal(data, value, json.RejectUnknownMembers(true))
	}

	if err != nil {
		return invalid(err)
	}

	return nil
}

// answer sends a result as 200 with JSON, or as 204 without one if it's nil. It returns why the call failed, or why
// its answer didn't leave.
func answer(writer http.ResponseWriter, result any, failed error) error {
	if failed == nil && result == nil {
		writer.WriteHeader(http.StatusNoContent)

		return nil
	}

	if failed == nil {
		body, err := json.Marshal(result)
		if err == nil && len(body) <= maxAnswer {
			writer.Header().Set("Content-Type", "application/json")

			_, err = writer.Write(body)
			if err != nil {
				return fmt.Errorf("send the answer: %w", err)
			}

			return nil
		}

		failed = failure(workloads.GuestInternal, "result_too_large", errors.Join(errSize, err))
	}

	fail(writer, failed)

	return failed
}

// fail sends the status and the reason of an error, with its text as valid UTF-8 and cut to maxText.
func fail(writer http.ResponseWriter, failed error) {
	status, body := refusal(failed)

	data, err := json.Marshal(body)
	if err != nil {
		status, data = http.StatusInternalServerError, nil
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)

	_, _ = writer.Write(data) // The host is gone, and there's nobody to tell.
}

func refusal(failed error) (int, guestclient.Error) {
	kind, reason := workloads.GuestInternal, "internal"

	known, found := errors.AsType[*workloads.GuestError](failed)
	if found && known != nil {
		kind, reason = known.Kind, known.Reason
	}

	status, listed := map[workloads.GuestErrorKind]int{
		workloads.GuestInternal:           http.StatusInternalServerError,
		workloads.GuestInvalid:            http.StatusBadRequest,
		workloads.GuestNotFound:           http.StatusNotFound,
		workloads.GuestAlreadyExists:      http.StatusConflict,
		workloads.GuestFailedPrecondition: http.StatusPreconditionFailed,
		workloads.GuestResourceExhausted:  http.StatusTooManyRequests,
		workloads.GuestDeadlineExceeded:   http.StatusGatewayTimeout,
		workloads.GuestUnavailable:        http.StatusServiceUnavailable,
		workloads.GuestCanceled:           statusCanceled,
	}[kind]
	if !listed {
		status = http.StatusInternalServerError
	}

	text := strings.ToValidUTF8(failed.Error(), "�")
	text = strings.ToValidUTF8(text[:min(len(text), maxText)], "") // drops half a character

	return status, guestclient.Error{Reason: reason, Message: text}
}
