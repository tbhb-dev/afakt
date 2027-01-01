// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	loginRoute   = "POST /v1/auth/login"
	whoamiRoute  = "GET /v1/auth/whoami"
	sessionRoute = "DELETE /v1/auth/session"

	// The limits are the worker API's: the most bytes of a body, and the most
	// connections that have proven nothing yet. RFC 0023, "Limits".
	bodyLimit   = 64 << 10
	maxUnproven = 64
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the af API needs the sign-ins, the authority, " +
		"the audit records, a log, and a clock")
	errNotProven     = errors.New("a route of the af API ran without its proof")
	errNoCertificate = errors.New("sign-in returned no certificate")
)

// SignIns is what the module of identity does for the af API. The methods are those
// of its use cases of af's sign-ins.
type SignIns interface {
	// Login fails with [identity.ErrAFRequest], [identity.ErrAFTokenRefused] or
	// [identity.ErrAFTokenUsed], which it records itself.
	Login(ctx context.Context, login identity.AFLogin) (
		*x509.Certificate, identity.Bundle, error)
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
	TokenKeys(ctx context.Context) (map[string]crypto.PublicKey, error)
}

// Audit writes the record of a certificate-authenticated request or of a refused proof.
type Audit interface {
	Access(ctx context.Context, signIn identity.AFCaller, route, address string) error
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
	guard    func(http.Handler) http.Handler
}

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.SignIns == nil || deps.Authority == nil || deps.Audit == nil ||
		deps.Log == nil || deps.Now == nil {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{loginRoute: {
		Schema: "af/v1/schemas/LoginRequest.yaml", Limit: bodyLimit, Refusal: nil,
	}}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the af API: %w", err)
	}

	return &Handler{deps: deps, problems: problems, guard: guard}, nil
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
		Middlewares:      []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// Options are the check of each request and the limits, for the server of the mux.
// That server adds its addresses and the TLS of [spiffe.AFAPIConfig]. A request has
// [httpserver.Timeout] for each of its parts.
func (h *Handler) Options() httpserver.Options {
	return httpserver.Options{
		Caller:      h.Caller,
		MaxUnproven: maxUnproven,
		BodyLimits: map[string]int64{
			loginRoute: bodyLimit, whoamiRoute: bodyLimit, sessionRoute: bodyLimit,
		},
	}
}

// Login signs af in with the token of its caller.
func (h *Handler) Login(
	ctx context.Context, message LoginRequestObject,
) (LoginResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	proof, ok := caller.Detail.(holder)
	if !ok {
		return nil, errNotProven
	}

	sent := message.Body

	certificate, bundle, err := h.deps.SignIns.Login(ctx, identity.AFLogin{
		TokenID: proof.tokenID, AFID: sent.Id,
		Computer: sent.Computer, Address: proof.address,
		Request: secrets.NewBytes([]byte(sent.CertificateRequest)),
	})
	if err != nil {
		return nil, loginFailure(err, proof.tokenID)
	}

	if certificate == nil {
		return nil, unavailable(errNoCertificate)
	}

	trust, err := inSPIFFE(bundle)
	if err != nil {
		return nil, unavailable(err)
	}

	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: certificate.Raw}

	return Login201JSONResponse{
		Certificate: string(pem.EncodeToMemory(block)),
		ExpiresAt:   stamp(certificate.NotAfter), TrustBundle: trust,
	}, nil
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

// loginFailure answers an error of a login with the token with this ID.
func loginFailure(err error, tokenID string) error {
	switch {
	case errors.Is(err, identity.ErrAFRequest):
		return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
			"the request isn't valid")
	case errors.Is(err, identity.ErrAFTokenRefused):
		return invalidToken()
	case errors.Is(err, identity.ErrAFTokenUsed):
		// The ID is from the token's subject, which the server signed.
		return problemdetails.New(http.StatusConflict, "TokenUsed",
			"another sign-in has used the token "+tokenID)
	default:
		return unavailable(err)
	}
}

// inSPIFFE writes a trust bundle in the SPIFFE format.
func inSPIFFE(bundle identity.Bundle) ([]byte, error) {
	domain, err := spiffe.ParseTrustDomain(bundle.TrustDomain)
	if err != nil {
		return nil, fmt.Errorf("write the trust bundle: %w", err)
	}

	made, err := spiffe.NewBundle(domain, bundle.Sequence, bundle.Authorities...)
	if err != nil {
		return nil, fmt.Errorf("write the trust bundle: %w", err)
	}

	return made.Marshal()
}

func stamp(instant time.Time) string { return instant.UTC().Format(time.RFC3339) }
