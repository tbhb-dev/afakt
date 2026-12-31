// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	sdk "go.tbhb.dev/afakt/sdk/go/admin"
)

// GetWorkerServer says which server the worker has.
func (h *Handler) GetWorkerServer(
	ctx context.Context, _ GetWorkerServerRequestObject,
) (GetWorkerServerResponseObject, error) {
	server, joined, err := h.worker.Server(ctx)
	if err != nil {
		return nil, err
	}

	var state sdk.WorkerServerState

	if joined {
		found := body(server)
		state.Server = &found
	}

	return GetWorkerServer200JSONResponse(state), nil
}

// JoinServer has the worker join the server of a pasted string, and finishes the join even
// if the caller goes away. Only the end of the server stops it.
func (h *Handler) JoinServer(
	ctx context.Context, request JoinServerRequestObject,
) (JoinServerResponseObject, error) {
	text := strings.TrimSpace(request.Body.JoinString)

	join, err := workloads.ParseJoinString(text)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), joinLimit)
	defer cancel()

	go func() {
		select {
		case <-httpserver.Stopping(ctx):
			cancel()
		case <-ctx.Done():
		}
	}()

	server, err := h.worker.Join(ctx, join, request.Body.Name)
	if err == nil {
		return JoinServer200JSONResponse(body(server)), nil
	}

	if refused, is := refusal(err); is {
		return refused, nil
	}

	// The rest goes to the log, and the join's own code wrote it.
	_, payload, _ := strings.Cut(text, "afakt_wt_")

	return nil, withheld(err, text, payload, join.JoinToken.Reveal())
}

// LeaveServer makes the worker forget its server.
func (h *Handler) LeaveServer(
	ctx context.Context, request LeaveServerRequestObject,
) (LeaveServerResponseObject, error) {
	err := h.worker.Leave(ctx, request.Body.NewKey)
	if err != nil {
		return nil, err
	}

	return LeaveServer204Response{}, nil
}

func body(server workloads.WorkerServer) sdk.WorkerServer {
	written := sdk.WorkerServer{
		Address: server.Address, TrustDomain: server.TrustDomain, WorkerID: nil,
	}
	if server.WorkerID != "" {
		written.WorkerID = &server.WorkerID
	}

	return written
}

// refusal is the answer to a join that the worker or its server refused. No text of it
// comes from the error.
func refusal(err error) (JoinServer409ApplicationProblemPlusJSONResponse, bool) {
	var answer JoinServer409ApplicationProblemPlusJSONResponse

	switch {
	case errors.Is(err, workloads.ErrWorkerHasServer):
		answer.Code, answer.Detail = "WorkerHasServer", "the worker has a server already"

		if has, found := errors.AsType[*workloads.WorkerHasServerError](err); found {
			server := body(has.Server)
			answer.Server = &server
		}
	case errors.Is(err, workloads.ErrWorkerWrongServer):
		answer.Code, answer.Detail = "WrongServer", "the server isn't the one of the string"
	case errors.Is(err, workloads.ErrWorkerTokenUsed):
		answer.Code, answer.Detail = "WorkerTokenUsed", "another worker has used the token"

		if used, found := errors.AsType[*workloads.WorkerTokenUsedError](err); found {
			answer.TokenID = &used.TokenID
		}
	case errors.Is(err, workloads.ErrWorkerTokenEnded):
		answer.Code, answer.Detail = "WorkerTokenEnded", "the token has ended"
	case errors.Is(err, workloads.ErrNameInUse):
		answer.Code, answer.Detail = "NameInUse", "another worker has the name"
	default:
		return answer, false
	}

	trace := [16]byte{}
	rand.Read(trace[:])

	answer.Status, answer.Title = http.StatusConflict, http.StatusText(http.StatusConflict)
	answer.TraceID = hex.EncodeToString(trace[:])

	return answer, true
}

// hidden is an error whose text has no secret. It's still the error that it was.
type hidden struct {
	cause error
	text  string
}

func (h hidden) Error() string { return h.text }
func (h hidden) Unwrap() error { return h.cause }

// withheld takes each secret out of the text of err, which the log gets.
func withheld(err error, secrets ...string) error {
	text := err.Error()

	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[secret]")
		}
	}

	return hidden{cause: err, text: text}
}

// known is how the API answers the other errors. The first match counts.
func known() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(workloads.ErrWorkerNoKeyStore, http.StatusServiceUnavailable,
			"NoKeyStore", "this computer has no store that the worker can use for its key"),
		apiroute.On(workloads.ErrInvalidJoinString, http.StatusBadRequest, "InvalidJoinString",
			"the string can't be used to join a server"),
		apiroute.On(workloads.ErrWorkerKeychain, http.StatusServiceUnavailable,
			"KeychainUnavailable", "the keychain doesn't answer"),
		apiroute.On(workloads.ErrWorkerServerAway, http.StatusServiceUnavailable,
			"ServerUnavailable", "the server doesn't answer"),
		apiroute.On(context.Canceled, http.StatusServiceUnavailable, apiroute.Cancelled,
			"the request was cancelled"),
		apiroute.On(context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout",
			"this took too long"),
	}
}

// fail answers the error of a method.
func (h *Handler) fail(writer http.ResponseWriter, request *http.Request, err error) {
	apiroute.Respond(h.problems, writer, request, apiroute.Find(known(), err), err)
}

func checkJoin(writer http.ResponseWriter, request *http.Request) error {
	var asked sdk.JoinRequest

	err := checkBody(writer, request, &asked, "joinString", "name")
	if err == nil && !workloads.ValidWorkerName(asked.Name) {
		err = apiroute.Invalid("name")
	}

	return err
}

func checkLeave(writer http.ResponseWriter, request *http.Request) error {
	return checkBody(writer, request, &sdk.LeaveRequest{NewKey: false}, "newKey")
}

// checkBody takes a body that's one object with the required members, and no query.
func checkBody[T any](
	writer http.ResponseWriter, request *http.Request, into *T, required ...string,
) error {
	raw, err := apiroute.Body(writer, request, "")
	if err != nil {
		return err
	}

	if apiroute.Object(raw, into, required...) != nil {
		return apiroute.Invalid()
	}

	return nil
}
