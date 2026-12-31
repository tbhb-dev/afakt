// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/workers"
)

var (
	// ErrTokenNotFound means that no worker token has this ID.
	ErrTokenNotFound = errors.New("worker token not found")
	// ErrTokenUsed means that a worker has joined with the token.
	ErrTokenUsed = errors.New("worker token used")

	errIncomplete = errors.New("the routes for worker tokens need a log, the tokens, " +
		"the authority, and the writer of the pasted string")
	// The error of the writer can quote the join token, so it never reaches the log.
	errNotPasted = errors.New("the string to paste couldn't be written")
)

// Token is the record of a worker token. It never has the token itself.
type Token struct {
	ID                   string
	CreatedAt, ExpiresAt time.Time
	// UsedBy is the ID of the worker that joined with it, or empty.
	UsedBy string
}

// Tokens is what the records of workers do with worker tokens.
type Tokens interface {
	CreateWorkerToken(ctx context.Context) (Token, error)
	WorkerTokens(ctx context.Context) ([]Token, error)
	// DeleteWorkerToken ends a token that nobody has used. It fails with
	// [ErrTokenNotFound] or [ErrTokenUsed].
	DeleteWorkerToken(ctx context.Context, id string) error
}

// Authority is what the authority does for a new worker token.
type Authority interface {
	// JoinToken signs the join token of a worker token. The issuer of the module
	// of identity has this method.
	JoinToken(ctx context.Context, tokenID string) (identity.Token, error)
	// TrustBundle returns the current trust bundle in the SPIFFE format.
	TrustBundle(ctx context.Context) ([]byte, error)
}

// TokenDeps is what the routes for worker tokens call.
type TokenDeps struct {
	Log       *slog.Logger
	Tokens    Tokens
	Authority Authority
	// Paste writes the string that a person pastes on the worker's computer, with
	// the server's address and trust domain.
	Paste func(joinToken secrets.Bytes, trustBundle []byte) (string, error)
}

// TokenHandler answers the operations on worker tokens.
type TokenHandler struct {
	StrictServerInterface // The group's other operations, which RegisterHTTP leaves out.

	deps     TokenDeps
	problems problemdetails.Errors
}

// NewTokenHandler returns the handler of the routes for worker tokens.
func NewTokenHandler(deps TokenDeps) (*TokenHandler, error) {
	if deps.Log == nil || deps.Tokens == nil || deps.Authority == nil || deps.Paste == nil {
		return nil, errIncomplete
	}

	return &TokenHandler{
		StrictServerInterface: nil, deps: deps, problems: problemdetails.Errors{Log: deps.Log},
	}, nil
}

// RegisterHTTP adds the routes for worker tokens to mux. They answer only a
// caller that the server of mux knows, and that has to be a person.
func (h *TokenHandler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})
	routes := apiwire.Routes{ServeMux: mux, Keep: func(pattern string) bool {
		return slices.Contains([]string{
			"POST /api/v1/worker-tokens",
			"GET /api/v1/worker-tokens",
			"DELETE /api/v1/worker-tokens/{id}",
		}, pattern)
	}}

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: routes, Middlewares: nil, ErrorHandlerFunc: h.problems.Request,
	})
}

// CreateWorkerToken creates a token. Only its answer has the string to paste.
func (h *TokenHandler) CreateWorkerToken(
	ctx context.Context, _ CreateWorkerTokenRequestObject,
) (CreateWorkerTokenResponseObject, error) {
	record, err := h.deps.Tokens.CreateWorkerToken(ctx)
	if err != nil {
		return nil, failure(err)
	}

	var bundle []byte

	joinToken, err := h.deps.Authority.JoinToken(ctx, record.ID)
	if err == nil {
		bundle, err = h.deps.Authority.TrustBundle(ctx)
	}

	if err != nil {
		unsigned := problemdetails.New(http.StatusServiceUnavailable, "SigningFailed",
			"the server can't sign a token for now: try again")

		return nil, fmt.Errorf("%w: %w", unsigned, err)
	}

	pasted, err := h.deps.Paste(joinToken.Value, bundle)
	if err != nil {
		return nil, errNotPasted
	}

	shown := tokenOf(record)

	return CreateWorkerToken201JSONResponse{
		Id: shown.Id, CreatedAt: shown.CreatedAt, ExpiresAt: shown.ExpiresAt, Token: pasted,
	}, nil
}

// ListWorkerTokens shows the records of the tokens.
func (h *TokenHandler) ListWorkerTokens(
	ctx context.Context, _ ListWorkerTokensRequestObject,
) (ListWorkerTokensResponseObject, error) {
	records, err := h.deps.Tokens.WorkerTokens(ctx)
	if err != nil {
		return nil, failure(err)
	}

	list := make([]api.WorkerToken, 0, len(records))
	for _, record := range records {
		list = append(list, tokenOf(record))
	}

	return ListWorkerTokens200JSONResponse{Tokens: list}, nil
}

// DeleteWorkerToken ends a token that nobody has used.
func (h *TokenHandler) DeleteWorkerToken(
	ctx context.Context, request DeleteWorkerTokenRequestObject,
) (DeleteWorkerTokenResponseObject, error) {
	err := h.deps.Tokens.DeleteWorkerToken(ctx, request.Id)
	if err != nil {
		return nil, failure(err)
	}

	return DeleteWorkerToken204Response{}, nil
}

func tokenOf(record Token) api.WorkerToken {
	shown := api.WorkerToken{
		Id:        record.ID,
		CreatedAt: record.CreatedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt: record.ExpiresAt.UTC().Format(time.RFC3339Nano),
		UsedBy:    nil,
	}
	if record.UsedBy != "" {
		shown.UsedBy = &record.UsedBy
	}

	return shown
}

// failure answers an error of the records. One without an answer here is a
// failure of the server.
func failure(err error) error {
	switch {
	case errors.Is(err, ErrTokenNotFound):
		return problemdetails.New(http.StatusNotFound, "NotFound", "no worker token has this ID")
	case errors.Is(err, ErrTokenUsed):
		return problemdetails.New(http.StatusConflict, "WorkerTokenUsed",
			"a worker has joined with this token: remove the worker to end it")
	case errors.Is(err, context.Canceled):
		return problemdetails.New(
			http.StatusServiceUnavailable,
			"Cancelled",
			"the request was cancelled",
		)
	default:
		return err
	}
}
