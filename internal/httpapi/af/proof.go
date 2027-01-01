// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The one check of a caller of the af API, and how a refused one is answered.

package af

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// The rules that refuse a proof, beside those of [spiffe.RefusalError.Rule].
const (
	// RuleNotIssued refuses a certificate that the server doesn't list.
	RuleNotIssued = "certificate-not-issued"
	// RuleNotSignedIn refuses a certificate without a current sign-in for its key.
	RuleNotSignedIn = "not-signed-in"
	// RuleTwoProofs refuses a certificate where the token is the proof.
	RuleTwoProofs = "two-proofs"

	serialBase = 16
)

// Refusal is a refused proof, as its audit record has it.
type Refusal struct {
	// Route is the pattern of the route, or empty for a path without one.
	Route, Rule, Address string
	// A certificate that the server doesn't list also has these, from the
	// certificate itself.
	AFID, Serial string
}

// holder is what Caller found out about the holder of a sign-in token.
type holder struct{ tokenID, address string }

// signedIn is what Caller found out about a certificate's sign-in.
type signedIn struct {
	signIn      identity.AFCaller
	certificate *x509.Certificate
}

// Caller says who makes a request on a mux with the routes. It's the one check of a
// caller: the server of the mux has it as its Options.Caller, so it runs at each
// request, because a certificate and a sign-in can end while a connection stays
// open. Every route takes a certificate of af, also one that's added later. Only the
// login takes a sign-in token instead.
//
// The request of a certificate goes on with a context that ends with its
// certificate, and with its sign-in.
func (h *Handler) Caller(request *http.Request) (httpserver.Caller, error) {
	if request.Pattern == loginRoute {
		return h.withToken(request)
	}

	return h.withCertificate(request)
}

// withToken checks the token of a login, before anything reads the body.
func (h *Handler) withToken(request *http.Request) (httpserver.Caller, error) {
	var caller httpserver.Caller

	if request.TLS != nil && len(request.TLS.PeerCertificates) > 0 {
		return caller, h.refuse(request, problemdetails.New(http.StatusUnauthorized,
			codeNotSignedIn, "send a sign-in token on a connection without a certificate"),
			Refusal{Route: "", Rule: RuleTwoProofs, Address: "", AFID: "", Serial: ""})
	}

	domain, err := h.domain()
	if err != nil {
		return caller, err
	}

	keys, err := h.deps.Authority.TokenKeys(request.Context())
	if err != nil {
		return caller, unavailable(err)
	}

	// Two headers are no proof, and neither is none.
	authorization := ""
	if values := request.Header.Values("Authorization"); len(values) == 1 {
		authorization = values[0]
	}

	token, err := spiffe.CheckAFToken(spiffe.NewSecret(authorization), domain,
		func(keyID string) (crypto.PublicKey, bool) {
			key, found := keys[keyID]

			return key, found
		})
	if err != nil {
		return caller, h.refuse(request, invalidToken(), failedCheck(err))
	}

	caller.ID = token.Subject.Part()
	caller.Detail = holder{tokenID: caller.ID, address: apiwire.CallerAddress(request)}

	return caller, nil
}

// withCertificate checks the certificate of a connection and its sign-in.
func (h *Handler) withCertificate(request *http.Request) (httpserver.Caller, error) {
	var caller httpserver.Caller

	domain, err := h.domain()
	if err != nil {
		return caller, err
	}

	now := h.deps.Now()

	afID, err := spiffe.AFAtRequest(request.TLS, domain, now)
	if err != nil {
		return caller, h.refuse(request, notSignedIn(), failedCheck(err))
	}

	certificate := request.TLS.PeerCertificates[0]
	certified, release := apiwire.WhileCertified(request.Context(), request.TLS, now)
	// Enter first, and check the sign-in after that. In the other order, the sign-in
	// can end between the two, and the request stays open.
	entered, done := h.deps.SignIns.EnterRequest(certified, afID.Part(), certificate)

	// Not with entered: an end right now has to read as one, and not as a failure.
	signIn, err := h.deps.SignIns.CheckRequest(request.Context(), afID.Part(), certificate)
	if err != nil {
		done()
		release()

		return caller, h.unchecked(request, afID.Part(), certificate, err)
	}

	if request.Pattern != "" {
		err = h.deps.Audit.Access(entered, signIn, request.Pattern, apiwire.CallerAddress(request))
		if err != nil {
			cause := context.Cause(entered)

			done()
			release()

			if errors.Is(cause, identity.ErrAFSignInEnded) ||
				errors.Is(cause, apiwire.ErrCertificateEnded) {
				return caller, notSignedIn()
			}

			return caller, auditUnavailable(err)
		}
	}

	// The server reads a body before the route's method runs, and that read watches
	// no context: closing the body ends it.
	body := request.Body
	stop := context.AfterFunc(entered, func() { _ = body.Close() })

	caller.ID = signIn.ID
	caller.Detail = signedIn{signIn: signIn, certificate: certificate}
	caller.Bound = request.WithContext(entered)
	caller.Release = func() {
		stop()
		done()
		release()
	}

	return caller, nil
}

// unchecked answers a certificate that didn't pass the check of its sign-in.
func (h *Handler) unchecked(
	request *http.Request, afID string, certificate *x509.Certificate, err error,
) error {
	// A failure of the database says nothing about the sign-in.
	if !errors.Is(err, identity.ErrAFNotSignedIn) {
		return unavailable(err)
	}

	refusal := Refusal{Route: "", Rule: RuleNotSignedIn, Address: "", AFID: "", Serial: ""}
	if errors.Is(err, identity.ErrCertificateUnknown) {
		refusal.Rule, refusal.AFID = RuleNotIssued, afID
		refusal.Serial = certificate.SerialNumber.Text(serialBase)

		h.deps.Log.WarnContext(request.Context(), "refused a certificate of af that this "+
			"server doesn't list: its sign-in ended, or somebody else has the authority's key",
			"af", afID, "serial", refusal.Serial, "address", apiwire.CallerAddress(request))
	}

	return h.refuse(request, notSignedIn(), refusal)
}

// refuse records a refused proof on the route of request, and returns its answer. It
// returns that the server can't write the record, which also refuses the request, in
// place of the answer.
func (h *Handler) refuse(request *http.Request, answer error, refusal Refusal) error {
	refusal.Route, refusal.Address = request.Pattern, apiwire.CallerAddress(request)

	// The record also gets written when the caller has gone.
	err := h.deps.Audit.Refused(context.WithoutCancel(request.Context()), refusal)
	if err != nil {
		return auditUnavailable(err)
	}

	return answer
}

func auditUnavailable(err error) error {
	return fmt.Errorf("%w: %w", problemdetails.New(http.StatusServiceUnavailable,
		"AuditUnavailable",
		"the server can't write its audit record for now: send the same request again"), err)
}

// domain is the trust domain of the authority.
func (h *Handler) domain() (spiffe.TrustDomain, error) {
	var none spiffe.TrustDomain

	bundle, err := h.deps.Authority.Bundle()
	if err != nil {
		return none, unavailable(err)
	}

	domain, err := spiffe.ParseTrustDomain(bundle.TrustDomain)
	if err != nil {
		return none, unavailable(err)
	}

	return domain, nil
}

// failedCheck is the refusal of a check of spiffe, whose error quotes no proof.
func failedCheck(err error) Refusal {
	refusal := Refusal{Route: "", Rule: "proof", Address: "", AFID: "", Serial: ""}
	if found, ok := errors.AsType[*spiffe.RefusalError](err); ok {
		refusal.Rule = found.Rule()
	}

	return refusal
}

// codeNotSignedIn is not-signed-in of RFC 0027, as the API spells a code.
const codeNotSignedIn = "NotSignedIn"

func notSignedIn() error {
	return problemdetails.New(http.StatusUnauthorized, codeNotSignedIn,
		"the connection needs a certificate of a sign-in of af that works now")
}

func invalidToken() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidToken",
		"the request needs a sign-in token that this server accepts now")
}

// unavailable answers a request that the server can't check or do for now. cause
// goes to the log, and has no proof in it.
func unavailable(cause error) error {
	answer := problemdetails.New(http.StatusServiceUnavailable, "DatabaseUnavailable",
		"the server can't answer for now: send the same request again")

	return fmt.Errorf("%w: %w", answer, cause)
}
