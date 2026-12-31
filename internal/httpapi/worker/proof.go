// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	joinRoute    = "POST /v1/join"
	renewalRoute = "POST /v1/token"
	whoamiRoute  = "GET /v1/whoami"

	// proofLimit is the most bytes of a token or a signed statement.
	proofLimit = 4 << 10
)

var (
	// ErrProofRefused means that a proof isn't one that the server accepts.
	ErrProofRefused = errors.New("the proof isn't accepted")

	// What a check of a proof says when it fails can quote the proof, so it never
	// reaches the log.
	errProofUnchecked = errors.New("a check of a proof failed")
	errNotProven      = errors.New("a route to join ran without its proof")
)

// RuleNotIssued is the rule that refuses a certificate that the server didn't issue.
const RuleNotIssued = "certificate-not-issued"

// RefusalError says which rule refused a proof. It's an [ErrProofRefused].
type RefusalError struct {
	// Rule is in lowercase words with dashes, for the audit record.
	Rule string
	// A certificate that the server didn't issue also has these, from the
	// certificate itself.
	WorkerID, Serial string
}

// Error names the rule.
func (e *RefusalError) Error() string { return ErrProofRefused.Error() + ": " + e.Rule }

// Unwrap makes a RefusalError an [ErrProofRefused].
func (e *RefusalError) Unwrap() error { return ErrProofRefused }

// Proofs checks what a caller of the worker API shows. A proof that it doesn't
// accept is a [RefusalError]. Any other error is a failure of the server. A
// certificate request is the text of the request's field, as it was sent.
type Proofs interface {
	// Certificate checks the certificates of a connection at now: that the
	// authority signed them, that the server knows the first one, that it hasn't
	// ended, and that its ID is a worker's. It returns that worker's ID.
	Certificate(ctx context.Context, chain []*x509.Certificate, now time.Time) (string, error)
	// JoinToken checks a join token's form, signature, end, audience and
	// subject, and returns its ID.
	JoinToken(ctx context.Context, token string, now time.Time) (string, error)
	// JoinStatement checks the statement of a join: its form, its end and its
	// audience, that lastingKey signed it, that its subject is the join token,
	// and that it's for this certificate request.
	JoinStatement(
		ctx context.Context, statement, tokenID string, lastingKey crypto.PublicKey,
		certificateRequest secrets.Bytes, now time.Time,
	) error
	// Statement checks the statement of a renewal in the same way, with the key
	// that lastingKey returns for the worker in its subject. It returns that
	// worker's ID.
	Statement(
		ctx context.Context, statement string, certificateRequest secrets.Bytes, now time.Time,
		lastingKey func(workerID string) (crypto.PublicKey, error),
	) (string, error)
}

// Audit writes the audit records of the routes to join.
type Audit interface {
	// Issued records a certificate that a worker's lasting key got, before it
	// leaves the server.
	Issued(
		ctx context.Context, workerID string, certificate *x509.Certificate, address string,
	) error
	// Refused records a refused proof on a route, which is named by its pattern.
	// The request is refused whatever happens to the record.
	Refused(ctx context.Context, route, address string, refusal RefusalError) error
}

// routeProof is what a route takes as its caller's proof.
type routeProof int

const (
	tokenAndStatement      routeProof = iota + 1 // A join token, and a statement in the body.
	certificateOrStatement                       // One of the two, and never both.
	certificateOnly
)

// routeProofs has the proof of each route, by its pattern. A route takes only its
// own proof and ignores any other, but a certificate that isn't a worker's fails on
// each of them.
func routeProofs() map[string]routeProof {
	proofs := map[string]routeProof{
		joinRoute:    tokenAndStatement,
		renewalRoute: certificateOrStatement,
	}
	for _, pattern := range []string{
		whoamiRoute, ReportRoute, outputRoute,
		"GET /v1/workload-instances/{id}/preparation",
		"GET /v1/workload-instances/{id}/input",
		"POST /v1/workload-instances/{id}/claim",
		"POST /v1/workload-instances/{id}/refusal",
		"POST /v1/workload-instances/{id}/outcome",
		"POST /v1/workload-instances/{id}/end",
	} {
		proofs[pattern] = certificateOnly
	}

	return proofs
}

// refused is the answer to a proof that isn't accepted, with what its record says.
type refused struct {
	answer  error
	refusal RefusalError
}

func (r *refused) Error() string { return r.answer.Error() }

// Unwrap returns the answer.
func (r *refused) Unwrap() error { return r.answer }

func refuse(answer error, rule string) error {
	return &refused{answer: answer, refusal: RefusalError{Rule: rule, WorkerID: "", Serial: ""}}
}

// Caller says who makes a request on a mux with the routes. It's the one
// check of a caller: the server of the mux has it as its Options.Caller, so it
// runs at each request, because a certificate can end, and a worker can be
// removed, while a connection stays open. The ID that it returns is the worker's,
// or at a join the join token's.
//
// Where a part of a proof is in the body, it reads the body, up to its limit, and
// leaves the same bytes for the handler.
func (h *Handler) Caller(request *http.Request) (httpserver.Caller, error) {
	var caller httpserver.Caller

	found, err := h.identify(request)
	if err != nil {
		return caller, h.record(request.Context(), request.Pattern, address(request), err)
	}

	caller.ID = found

	return caller, nil
}

// identify checks the proof that the route takes, and returns the ID of its owner.
func (h *Handler) identify(request *http.Request) (string, error) {
	now := h.join.Now()

	certified, err := h.certified(request, now)
	if err != nil {
		return "", err
	}

	needed := routeProofs()[request.Pattern]

	switch {
	case needed == tokenAndStatement:
		return h.identifyJoin(request, now)
	case needed == certificateOrStatement && certified == "":
		return h.identifyRenewal(request, now)
	case needed == certificateOrStatement && len(request.Header.Values("Authorization")) > 0:
		return "", refuse(problemdetails.New(http.StatusUnauthorized, "TooManyProofs",
			"send the certificate or the statement, and not both"), "two-proofs")
	case certified != "":
		return certified, h.checkWorker(request.Context(), certified, invalidCertificate())
	case needed == 0:
		// A path without a route gets the same answer from any caller.
		return "", problemdetails.New(http.StatusNotFound, "NotFound", "no such route")
	default:
		return "", refuse(invalidCertificate(), "missing-certificate")
	}
}

// certified checks the certificate of a connection, which fails on every route when
// it isn't a worker's. It returns the worker's ID, or empty without a certificate.
func (h *Handler) certified(request *http.Request, now time.Time) (string, error) {
	if request.TLS == nil || len(request.TLS.PeerCertificates) == 0 {
		return "", nil
	}

	workerID, err := h.join.Proofs.Certificate(
		request.Context(), request.TLS.PeerCertificates, now,
	)
	if err != nil {
		return "", refusal(err, invalidCertificate())
	}

	return workerID, nil
}

// identifyJoin checks the form of the request, then the token, then the statement.
func (h *Handler) identifyJoin(request *http.Request, now time.Time) (string, error) {
	token, ok := bearer(request)
	if !ok {
		return "", refuse(invalidToken(), "form")
	}

	var body api.JoinRequest

	err := peek(request, &body)
	if err != nil {
		return "", err
	}

	csr, csrErr := certificateRequest(body.CertificateRequest)
	lastingKey, _, keyErr := publicKey(body.LastingKey)

	if csrErr != nil || keyErr != nil {
		return "", invalid()
	}

	tokenID, err := h.join.Proofs.JoinToken(request.Context(), token, now)
	if err != nil {
		return "", refusal(err, invalidToken())
	}

	if csr.CheckSignature() != nil {
		return "", invalid()
	}

	if !compactJWT(body.Statement) {
		return "", refuse(invalidStatement(), "form")
	}

	err = h.join.Proofs.JoinStatement(request.Context(), body.Statement, tokenID, lastingKey,
		secrets.NewBytes([]byte(body.CertificateRequest)), now)
	if err != nil {
		return "", refusal(err, invalidStatement())
	}

	return tokenID, nil
}

// identifyRenewal checks the statement of a renewal without a certificate.
func (h *Handler) identifyRenewal(request *http.Request, now time.Time) (string, error) {
	statement, ok := bearer(request)
	if !ok {
		return "", refuse(invalidStatement(), "form")
	}

	var body api.RenewalRequest

	err := peek(request, &body)
	if err != nil {
		return "", err
	}

	csr, err := certificateRequest(body.CertificateRequest)
	if err != nil {
		return "", refuse(invalidStatement(), "certificate-request")
	}

	workerID, err := h.workerOfStatement(request.Context(), statement,
		secrets.NewBytes([]byte(body.CertificateRequest)), now)
	if err != nil {
		return "", err
	}

	if csr.CheckSignature() != nil {
		return "", invalid()
	}

	return workerID, nil
}

// checkWorker refuses a worker that the records don't have, or no longer.
func (h *Handler) checkWorker(ctx context.Context, workerID string, unknown error) error {
	_, err := h.join.Records.Worker(ctx, workerID)
	if err != nil {
		return recordFailure(err, unknown)
	}

	return nil
}

func (h *Handler) workerOfStatement(
	ctx context.Context, statement string, csr secrets.Bytes, now time.Time,
) (string, error) {
	var lookup error

	workerID, err := h.join.Proofs.Statement(ctx, statement, csr, now,
		func(id string) (crypto.PublicKey, error) {
			der, failed := h.join.Records.LastingKey(ctx, id)
			if failed != nil {
				lookup = failed

				return nil, fmt.Errorf("look up the lasting key: %w", failed)
			}

			key, failed := x509.ParsePKIXPublicKey(der)
			if failed != nil {
				lookup = fmt.Errorf("read the stored lasting key: %w", failed)

				return nil, lookup
			}

			return key, nil
		})

	switch {
	case lookup != nil:
		return "", recordFailure(lookup, invalidStatement())
	case err != nil:
		return "", refusal(err, invalidStatement())
	}

	// Only after the signature, so that only the key's owner learns of a removal.
	return workerID, h.checkWorker(ctx, workerID, invalidStatement())
}

// record writes the audit record of a refused proof: each one at the join and at a
// renewal, and on any route one of a certificate that the server didn't issue,
// which the log also warns about. It returns the answer to the request: err, or
// that the server can't write the record, which also refuses it.
func (h *Handler) record(ctx context.Context, route, from string, err error) error {
	found, ok := errors.AsType[*refused](err)
	if !ok {
		return err
	}

	switch {
	case found.refusal.Rule == RuleNotIssued:
		h.problems.Log.WarnContext(ctx, "refused a certificate of a worker that this server "+
			"didn't issue: somebody else may have the authority's key",
			"worker", found.refusal.WorkerID, "serial", found.refusal.Serial, "address", from)
	case route != joinRoute && route != renewalRoute:
		return err
	}

	failed := h.join.Audit.Refused(ctx, route, from, found.refusal)
	if failed != nil {
		return fmt.Errorf("%w: %w", unrecorded(), failed)
	}

	return err
}

// unrecorded answers a request whose audit record the server can't write.
func unrecorded() error {
	return problemdetails.New(http.StatusServiceUnavailable, "AuditUnavailable",
		"the server can't write its audit record for now: send the same request again")
}

// proven is what a method of a route to join gets about its request, whose caller
// Caller has proven.
type proven struct {
	// worker is the caller of a whoami.
	worker workloads.WorkerRecord
	// workerID is the caller of a renewal, and byKey says that its lasting key
	// proved it.
	workerID string
	byKey    bool
	// joining is what a join asks the records for.
	joining Joining
	// request is the certificate request in PEM.
	request secrets.Bytes
	// address is the caller's IP address.
	address string
}

type provenKey struct{}

// errCertificateEnded ends what a request waits for once its certificate has ended.
var errCertificateEnded = errors.New("the caller's certificate has ended")

// prove gives the method of a route to join what the request and its caller say. It
// checks no proof again. The method of any other route runs only while the caller's
// certificate and worker last.
func (h *Handler) prove(next StrictHandlerFunc, _ string) StrictHandlerFunc {
	return func(
		ctx context.Context, writer http.ResponseWriter, request *http.Request, body any,
	) (any, error) {
		switch body.(type) {
		case JoinWorkerRequestObject, RenewWorkerCertificateRequestObject, GetWhoamiRequestObject:
		default:
			return h.whileProven(ctx, next, writer, request, body)
		}

		who, err := h.gather(ctx, request, body)
		if err != nil {
			return nil, err
		}

		return next(context.WithValue(ctx, provenKey{}, who), writer, request, body)
	}
}

// whileProven runs next, and ends what it waits for when the caller's certificate
// ends. A request that fails once the caller's certificate or worker has ended gets the
// answer that says so, and the worker then asks again.
func (h *Handler) whileProven(
	ctx context.Context, next StrictHandlerFunc, writer http.ResponseWriter,
	request *http.Request, body any,
) (any, error) {
	caller, _ := httpserver.CallerFrom(ctx)
	if caller.ID == "" {
		return nil, errNotProven
	}

	if request.TLS != nil && len(request.TLS.PeerCertificates) > 0 {
		left := request.TLS.PeerCertificates[0].NotAfter.Sub(h.join.Now())

		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeoutCause(ctx, left, errCertificateEnded)
		defer cancel()
	}

	answer, err := next(ctx, writer, request, body)
	if err == nil {
		return answer, nil
	}

	_, gone := h.join.Records.Worker(context.WithoutCancel(ctx), caller.ID)

	switch {
	case errors.Is(gone, workloads.ErrRemoved):
		return nil, removedWorker()
	case errors.Is(context.Cause(ctx), errCertificateEnded):
		return nil, invalidCertificate()
	default:
		return answer, err
	}
}

func removedWorker() error {
	return problemdetails.New(http.StatusForbidden, "WorkerRemoved", "somebody removed this worker")
}

func (h *Handler) gather(ctx context.Context, request *http.Request, body any) (proven, error) {
	var who proven

	// A server that didn't ask Caller has no ID for its caller.
	caller, _ := httpserver.CallerFrom(ctx)
	if caller.ID == "" {
		return who, errNotProven
	}

	who.address = address(request)

	switch message := body.(type) {
	case JoinWorkerRequestObject:
		return gatherJoin(who, caller.ID, message)
	case RenewWorkerCertificateRequestObject:
		return gatherRenewal(who, caller.ID, request, message)
	default:
		record, err := h.join.Records.Worker(ctx, caller.ID)
		if err != nil {
			return who, recordFailure(err, invalidCertificate())
		}

		who.worker = record

		return who, nil
	}
}

// gatherJoin is what a join asks the records for, with the token of its caller.
func gatherJoin(who proven, tokenID string, message JoinWorkerRequestObject) (proven, error) {
	sent := message.Body

	_, der, err := publicKey(sent.LastingKey)
	if err != nil {
		return who, err
	}

	who.request = secrets.NewBytes([]byte(sent.CertificateRequest))
	who.joining = Joining{
		TokenID: tokenID, LastingKey: der, Name: sent.Name, Version: sent.Version,
		OS: sent.Labels.Os, Architecture: sent.Labels.Architecture,
		Hypervisor: sent.Labels.Hypervisor, Address: who.address,
	}

	return who, nil
}

// gatherRenewal takes the certificate request of a renewal.
func gatherRenewal(
	who proven, workerID string, request *http.Request,
	message RenewWorkerCertificateRequestObject,
) (proven, error) {
	who.workerID = workerID
	who.byKey = request.TLS == nil || len(request.TLS.PeerCertificates) == 0
	who.request = secrets.NewBytes([]byte(message.Body.CertificateRequest))

	// Caller reads the body only for a statement.
	csr, err := certificateRequest(message.Body.CertificateRequest)
	if err != nil || !who.byKey && csr.CheckSignature() != nil {
		return who, invalid()
	}

	return who, nil
}

// peek reads the body of a request whose proof is partly in it, up to its limit, and
// leaves the request with the same bytes for what comes after.
func peek(request *http.Request, into any) error {
	tooLarge := problemdetails.New(http.StatusRequestEntityTooLarge, "RequestTooLarge",
		"the request is too large")

	// Before it reads, so that a client that waits for "100 Continue" sends nothing.
	if request.ContentLength > bodyLimit {
		return tooLarge
	}

	raw, err := io.ReadAll(io.LimitReader(request.Body, bodyLimit+1))

	switch {
	case err != nil:
		return invalid()
	case len(raw) > bodyLimit:
		return tooLarge
	}

	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))

	// The handler's decoder reads the first value of the body too.
	if json.NewDecoder(bytes.NewReader(raw)).Decode(into) != nil {
		return invalid()
	}

	return nil
}

// address is the IP address of a request's caller, or empty.
func address(request *http.Request) string {
	from, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil {
		return ""
	}

	return from.Addr().WithZone("").Unmap().String()
}

// bearer reads the one Authorization header of a request. It refuses one that
// doesn't have Bearer and a token in the form of a JWT.
func bearer(request *http.Request) (string, bool) {
	values := request.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}

	token, ok := strings.CutPrefix(values[0], "Bearer ")

	return token, ok && compactJWT(token)
}

// compactJWT says whether a token has three parts and isn't too long.
func compactJWT(token string) bool {
	return len(token) <= proofLimit && strings.Count(token, ".") == 2
}

// block reads text that is one PEM block of a type, without anything around it.
func block(text, kind string) ([]byte, error) {
	decoded, rest := pem.Decode([]byte(text))
	if decoded == nil || decoded.Type != kind || len(rest) > 0 ||
		!strings.HasPrefix(text, "-----BEGIN ") {
		return nil, invalid()
	}

	return decoded.Bytes, nil
}

func certificateRequest(text string) (*x509.CertificateRequest, error) {
	der, err := block(text, "CERTIFICATE REQUEST")
	if err != nil {
		return nil, err
	}

	request, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, invalid()
	}

	return request, nil
}

// publicKey reads a public key, and returns it also in the form that the records
// keep.
func publicKey(text string) (crypto.PublicKey, []byte, error) {
	der, err := block(text, "PUBLIC KEY")
	if err != nil {
		return nil, nil, err
	}

	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, nil, invalid()
	}

	return key, der, nil
}

// refusal answers an error of a check: answer for a proof that isn't accepted,
// and otherwise a failure of the server.
func refusal(err, answer error) error {
	if found, ok := errors.AsType[*RefusalError](err); ok {
		return &refused{answer: answer, refusal: *found}
	}

	if errors.Is(err, ErrProofRefused) {
		return refuse(answer, "proof")
	}

	return errProofUnchecked
}

func invalidToken() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidToken",
		"the request needs a join token that this server accepts now")
}

func invalidStatement() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidStatement",
		"the request needs a statement that the lasting key signed for it")
}

func invalidCertificate() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidCertificate",
		"the connection needs a certificate of a worker that works now")
}
