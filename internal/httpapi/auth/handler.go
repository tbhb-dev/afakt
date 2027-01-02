// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/auth"
)

const notFound = "NotFound"

var (
	_ StrictServerInterface = (*Handler)(nil)

	errDeps = errors.New("the routes of auth need a log, the sign-ins, and the authority")
	// The error of the writer can quote the token, so it never reaches the log.
	errNotPasted = errors.New("the string to paste couldn't be written")
)

// SignIns is what the routes call. The module of identity has these use cases.
type SignIns interface {
	CreateToken(ctx context.Context, actor string) (identity.AFToken, identity.Token, error)
	ListTokens(ctx context.Context) ([]identity.AFToken, error)
	DeleteToken(ctx context.Context, actor, tokenID string) error
	ListSignIns(ctx context.Context) ([]identity.AFSignIn, error)
	DeleteSignIn(ctx context.Context, actor, afID string) error
}

// Authority has the trust bundle that goes into the pasted string.
type Authority interface {
	// TrustBundle returns the current trust bundle in the SPIFFE format.
	TrustBundle(ctx context.Context) ([]byte, error)
}

// Deps is what the routes call.
type Deps struct {
	Log       *slog.Logger
	SignIns   SignIns
	Authority Authority
	// Paste writes the string that a person pastes on the computer of af, with the
	// address of the af API and the trust domain. It's nil without that address, and the
	// server then creates no token.
	Paste func(token secrets.Bytes, trustBundle []byte) (string, error)
}

// Handler answers the operations of the group auth.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
}

// New returns the handler of the group auth.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.SignIns == nil || deps.Authority == nil {
		return nil, errDeps
	}

	return &Handler{deps: deps, problems: problemdetails.Errors{Log: deps.Log}}, nil
}

// RegisterHTTP adds the routes of the group to mux. Only the mux of the server's own
// socket gets them: they answer a caller that the server of mux knows, and that has to be
// the server's own user.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: h.problems.Request,
	})
}

// CreateAuthToken creates a token. Only its answer has the string to paste.
func (h *Handler) CreateAuthToken(
	ctx context.Context, _ CreateAuthTokenRequestObject,
) (CreateAuthTokenResponseObject, error) {
	if h.deps.Paste == nil {
		return nil, problemdetails.New(http.StatusConflict, "AFAPIOriginNotSet",
			"the server has no address for af: set server.af_api_origin, and start it again")
	}

	// Before the token, so that a failure here leaves none.
	bundle, err := h.deps.Authority.TrustBundle(ctx)
	if err != nil {
		return nil, failure(err)
	}

	record, token, err := h.deps.SignIns.CreateToken(ctx, actor(ctx))
	if err != nil {
		return nil, failure(err)
	}

	pasted, err := h.deps.Paste(token.Value, bundle)
	if err != nil {
		return nil, errNotPasted
	}

	return CreateAuthToken201JSONResponse{
		Id: record.ID, ExpiresAt: stamp(record.ExpiresAt), Token: pasted,
	}, nil
}

// ListAuthTokens shows the records of the tokens, and who used each.
func (h *Handler) ListAuthTokens(
	ctx context.Context, _ ListAuthTokensRequestObject,
) (ListAuthTokensResponseObject, error) {
	records, err := h.deps.SignIns.ListTokens(ctx)
	if err != nil {
		return nil, failure(err)
	}

	list := make([]api.AuthToken, 0, len(records))
	for _, record := range records {
		shown := api.AuthToken{Id: record.ID, ExpiresAt: stamp(record.ExpiresAt), UsedBy: nil}
		if !record.UsedAt.IsZero() {
			shown.UsedBy = &api.AuthTokenUse{SessionID: record.AFID, Computer: record.Computer}
		}

		list = append(list, shown)
	}

	return ListAuthTokens200JSONResponse{Tokens: list}, nil
}

// DeleteAuthToken ends a token that nobody has used.
func (h *Handler) DeleteAuthToken(
	ctx context.Context, request DeleteAuthTokenRequestObject,
) (DeleteAuthTokenResponseObject, error) {
	err := h.deps.SignIns.DeleteToken(ctx, actor(ctx), request.Id)
	if err != nil {
		return nil, failure(err)
	}

	return DeleteAuthToken204Response{}, nil
}

// ListAuthSessions shows the sign-ins.
func (h *Handler) ListAuthSessions(
	ctx context.Context, _ ListAuthSessionsRequestObject,
) (ListAuthSessionsResponseObject, error) {
	signIns, err := h.deps.SignIns.ListSignIns(ctx)
	if err != nil {
		return nil, failure(err)
	}

	list := make([]api.AuthSession, 0, len(signIns))
	for _, signIn := range signIns {
		shown := api.AuthSession{
			Id: signIn.ID, Computer: signIn.Computer, SignedInAt: stamp(signIn.SignedInAt),
			CertificateExpiresAt: nil,
		}
		if !signIn.CertificateUntil.IsZero() {
			until := stamp(signIn.CertificateUntil)
			shown.CertificateExpiresAt = &until
		}

		list = append(list, shown)
	}

	return ListAuthSessions200JSONResponse{Sessions: list}, nil
}

// DeleteAuthSession ends a sign-in.
func (h *Handler) DeleteAuthSession(
	ctx context.Context, request DeleteAuthSessionRequestObject,
) (DeleteAuthSessionResponseObject, error) {
	err := h.deps.SignIns.DeleteSignIn(ctx, actor(ctx), request.Id)
	if err != nil {
		return nil, failure(err)
	}

	return DeleteAuthSession204Response{}, nil
}

// actor names the person behind the request, as a record keeps it.
func actor(ctx context.Context) string {
	caller, _ := httpserver.CallerFrom(ctx)

	return caller.Actor
}

func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// failure answers an error of the use cases. No answer quotes the request. An error
// without an answer here is a failure of the server.
func failure(err error) error {
	switch {
	case errors.Is(err, identity.ErrAFTokenNotFound):
		return problemdetails.New(http.StatusNotFound, notFound, "no sign-in token has this ID")
	case errors.Is(err, identity.ErrAFTokenUsed):
		return problemdetails.New(http.StatusConflict, "TokenUsed",
			"somebody has signed in with this token: `afakt auth token list` shows the "+
				"sign-in's ID, and `afakt auth delete ID` ends that sign-in")
	case errors.Is(err, identity.ErrAFSignInNotFound):
		return problemdetails.New(http.StatusNotFound, notFound, "no sign-in has this ID")
	case errors.Is(err, context.Canceled):
		return problemdetails.New(http.StatusServiceUnavailable, "Cancelled",
			"the request was cancelled")
	default:
		return err
	}
}
