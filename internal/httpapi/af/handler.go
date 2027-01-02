// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	// The most connections that have proven nothing yet, as the worker API has it.
	// RFC 0023, "Limits".
	maxUnproven = 64
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the af API needs the sign-ins, the authority, " +
		"the audit records, a log, and a clock")
	errNotProven = errors.New("a route of the af API ran without its proof")
)

// SignIns is what the module of identity does for the af API. The methods are those
// of its use cases of af's sign-ins.
type SignIns interface {
	// EnterRequest returns a context that ends when the sign-in ends or gets another
	// key than the certificate's.
	EnterRequest(
		ctx context.Context, afID string, presented *x509.Certificate,
	) (context.Context, func())
	// CheckRequest fails with [identity.ErrAFNotSignedIn] unless the certificate is
	// listed and has the key of a current sign-in.
	CheckRequest(
		ctx context.Context, afID string, presented *x509.Certificate,
	) (identity.AFCaller, error)
	// Logout ends the sign-in of the certificate, and fails with
	// [identity.ErrAFNotSignedIn] if the certificate's key is no longer its key.
	Logout(ctx context.Context, afID string, presented *x509.Certificate) error
}

// Authority is what the checks need of the server's authority. The issuer of the
// module of identity has these methods.
type Authority interface {
	Bundle() (identity.Bundle, error)
}

// Audit writes the audit record of a refused proof. The request is refused whatever
// happens to the record.
type Audit interface {
	Refused(ctx context.Context, refusal Refusal) error
}

// Deps is what the handler calls.
type Deps struct {
	SignIns   SignIns
	Authority Authority
	Audit     Audit
	Log       *slog.Logger
	// Now is the clock that each certificate is checked by.
	Now func() time.Time
}

// Handler serves the af API.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
}

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.SignIns == nil || deps.Authority == nil || deps.Audit == nil ||
		deps.Log == nil || deps.Now == nil {
		return nil, errIncomplete
	}

	return &Handler{deps: deps, problems: problemdetails.Errors{Log: deps.Log}}, nil
}

// RegisterHTTP adds the routes to mux. The server of the mux has to have the
// [Handler.Options], because no route checks who calls.
func (h *Handler) RegisterHTTP(mux ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux,
		Middlewares:      nil,
		ErrorHandlerFunc: h.problems.Request,
	})
}

// Options are the check of each request and its limits, for the server of the mux.
// That server adds its addresses and the TLS of [spiffe.AFAPIConfig]. A request has
// [httpserver.Timeout] for each of its parts.
func (h *Handler) Options() httpserver.Options {
	return httpserver.Options{
		Caller:      h.Caller,
		MaxUnproven: maxUnproven,
	}
}

// GetWhoami shows the sign-in of the certificate.
func (h *Handler) GetWhoami(
	ctx context.Context, _ GetWhoamiRequestObject,
) (GetWhoamiResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	who, ok := caller.Detail.(signedIn)
	if !ok {
		return nil, errNotProven
	}

	return GetWhoami200JSONResponse{
		Id: who.signIn.ID, Computer: who.signIn.Computer,
		ExpiresAt: stamp(who.signIn.CertificateUntil),
	}, nil
}

// DeleteSession ends the sign-in of the certificate.
func (h *Handler) DeleteSession(
	ctx context.Context, _ DeleteSessionRequestObject,
) (DeleteSessionResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	who, ok := caller.Detail.(signedIn)
	if !ok {
		return nil, errNotProven
	}

	err := h.deps.SignIns.Logout(ctx, who.signIn.ID, who.certificate)
	if err == nil {
		return DeleteSession204Response{}, nil
	}

	// An end of the sign-in or of the certificate meanwhile ends this request too.
	cause := context.Cause(ctx)
	if errors.Is(err, identity.ErrAFNotSignedIn) ||
		errors.Is(cause, identity.ErrAFSignInEnded) ||
		errors.Is(cause, apiwire.ErrCertificateEnded) {
		return nil, notSignedIn()
	}

	return nil, unavailable(err)
}

func stamp(instant time.Time) string { return instant.UTC().Format(time.RFC3339) }
