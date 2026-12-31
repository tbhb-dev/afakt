// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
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

// Proofs checks what a caller of the worker API shows. A proof that it doesn't
// accept is an [ErrProofRefused]. Any other error is a failure of the server.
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
		certificateRequest []byte, now time.Time,
	) error
	// Statement checks the statement of a renewal in the same way, with the key
	// that lastingKey returns for the worker in its subject. It returns that
	// worker's ID.
	Statement(
		ctx context.Context, statement string, certificateRequest []byte, now time.Time,
		lastingKey func(workerID string) (crypto.PublicKey, error),
	) (string, error)
}

// routeProof is what a route takes as its caller's proof.
type routeProof int

const (
	tokenAndStatement      routeProof = iota + 1 // A join token, and a statement in the body.
	certificateOrStatement                       // One of the two, and never both.
	certificateOnly
)

// routeProofs has the proof of each route to join, by the name of its operation.
// A route takes only its own proof and ignores any other, but a certificate that
// isn't a worker's fails on each of them.
func routeProofs() map[string]routeProof {
	return map[string]routeProof{
		"JoinWorker":             tokenAndStatement,
		"RenewWorkerCertificate": certificateOrStatement,
		"GetWhoami":              certificateOnly,
	}
}

// proven is what the proof of a request says. The methods take the identity of
// their caller from here, and from nothing else in the request.
type proven struct {
	// worker is the caller, after a certificate or a renewal's statement.
	worker workloads.WorkerRecord
	// joining is what a join asks the records for.
	joining Joining
	// request is the certificate request in PEM, whose signature fits.
	request secrets.Bytes
}

type provenKey struct{}

// prove checks the proof of a route to join, before its method. It checks at each
// request, because a certificate can end, and a worker can be removed, while a
// connection stays open.
func (h *Handler) prove(next StrictHandlerFunc, operation string) StrictHandlerFunc {
	needed, known := routeProofs()[operation]
	if !known {
		return next
	}

	return func(
		ctx context.Context, writer http.ResponseWriter, request *http.Request, body any,
	) (any, error) {
		who, err := h.check(ctx, needed, request, body)
		if err != nil {
			return nil, err
		}

		return next(context.WithValue(ctx, provenKey{}, who), writer, request, body)
	}
}

func (h *Handler) check(
	ctx context.Context, needed routeProof, request *http.Request, body any,
) (proven, error) {
	var (
		who      proven
		workerID string
		err      error
	)

	now := h.join.Now()

	if request.TLS != nil && len(request.TLS.PeerCertificates) > 0 {
		workerID, err = h.join.Proofs.Certificate(ctx, request.TLS.PeerCertificates, now)
		if err != nil {
			return who, refusal(err, invalidCertificate())
		}
	}

	switch message := body.(type) {
	case JoinWorkerRequestObject:
		if needed == tokenAndStatement {
			return h.checkJoin(ctx, request, message, now)
		}
	case RenewWorkerCertificateRequestObject:
		if needed == certificateOrStatement {
			return h.checkRenewal(ctx, request, message, workerID, now)
		}
	case GetWhoamiRequestObject:
		if needed == certificateOnly {
			who.worker, err = h.workerOfCertificate(ctx, workerID)

			return who, err
		}
	}

	return who, errNotProven
}

// checkJoin checks the form of the request, then the token, then the statement.
func (h *Handler) checkJoin(
	ctx context.Context, request *http.Request, message JoinWorkerRequestObject, now time.Time,
) (proven, error) {
	var who proven

	body := message.Body

	token, ok := bearer(request)
	if !ok {
		return who, invalidToken()
	}

	csr, csrErr := certificateRequest(body.CertificateRequest)
	lastingKey, der, keyErr := publicKey(body.LastingKey)

	if csrErr != nil || keyErr != nil {
		return who, invalid()
	}

	tokenID, err := h.join.Proofs.JoinToken(ctx, token, now)
	if err != nil {
		return who, refusal(err, invalidToken())
	}

	if csr.CheckSignature() != nil {
		return who, invalid()
	}

	if !compactJWT(body.Statement) {
		return who, invalidStatement()
	}

	err = h.join.Proofs.JoinStatement(ctx, body.Statement, tokenID, lastingKey, csr.Raw, now)
	if err != nil {
		return who, refusal(err, invalidStatement())
	}

	who.request = secrets.NewBytes([]byte(body.CertificateRequest))
	who.joining = Joining{
		TokenID:      tokenID,
		LastingKey:   der,
		Name:         body.Name,
		Version:      body.Version,
		OS:           body.Labels.Os,
		Architecture: body.Labels.Architecture,
		Hypervisor:   body.Labels.Hypervisor,
	}

	return who, nil
}

// checkRenewal takes the certificate of workerID, or without one a statement.
func (h *Handler) checkRenewal(
	ctx context.Context, request *http.Request, message RenewWorkerCertificateRequestObject,
	workerID string, now time.Time,
) (proven, error) {
	var who proven

	if workerID != "" && len(request.Header.Values("Authorization")) > 0 {
		return who, problemdetails.New(http.StatusUnauthorized, "TooManyProofs",
			"send the certificate or the statement, and not both")
	}

	csr, csrErr := certificateRequest(message.Body.CertificateRequest)

	var err error

	if workerID != "" {
		who.worker, err = h.workerOfCertificate(ctx, workerID)
	} else {
		statement, ok := bearer(request)
		if !ok || csrErr != nil {
			return who, invalidStatement()
		}

		who.worker, err = h.workerOfStatement(ctx, statement, csr.Raw, now)
	}

	if err != nil {
		return who, err
	}

	if csrErr != nil || csr.CheckSignature() != nil {
		return who, invalid()
	}

	who.request = secrets.NewBytes([]byte(message.Body.CertificateRequest))

	return who, nil
}

func (h *Handler) workerOfCertificate(
	ctx context.Context, workerID string,
) (workloads.WorkerRecord, error) {
	if workerID == "" {
		return workloads.WorkerRecord{}, invalidCertificate()
	}

	record, err := h.join.Records.Worker(ctx, workerID)
	if err != nil {
		return record, recordFailure(err, invalidCertificate())
	}

	return record, nil
}

func (h *Handler) workerOfStatement(
	ctx context.Context, statement string, csr []byte, now time.Time,
) (workloads.WorkerRecord, error) {
	var (
		lookup error
		none   workloads.WorkerRecord
	)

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
		return none, recordFailure(lookup, invalidStatement())
	case err != nil:
		return none, refusal(err, invalidStatement())
	}

	record, err := h.join.Records.Worker(ctx, workerID)
	if err != nil {
		return none, recordFailure(err, invalidStatement())
	}

	return record, nil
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

// refusal answers an error of a check: refused for a proof that isn't accepted,
// and otherwise a failure of the server.
func refusal(err, refused error) error {
	if errors.Is(err, ErrProofRefused) {
		return refused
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
