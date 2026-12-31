// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// Membership is what a worker with this folder and this key joins its server
// with, over the network.
func Membership(folder workerrecord.Folder, key *workerkey.Keeper) app.Membership {
	return app.Membership{
		Records: records{folder}, Key: key, NewRequest: workerkey.NewRequest,
		Connect: func(address string, config *tls.Config) (app.Link, error) {
			return connect(address, config)
		},
		Now: time.Now, Random: rand.Float64,
	}
}

// SessionClient returns the worker API's client for the rest of the worker,
// which sends each request with the session's present certificate.
func SessionClient(session *app.Session) (*worker.ClientWithResponses, error) {
	client, err := worker.NewClientWithResponses(session.URL(), worker.WithHTTPClient(session))
	if err != nil {
		return nil, fmt.Errorf("create the worker API client: %w", err)
	}

	return client, nil
}

// errortype can't tell how these types are used otherwise.
var (
	_ error = x509.CertificateInvalidError{Cert: nil, Reason: 0, Detail: ""}
	_ error = (*net.OpError)(nil)
)

// link is the worker API over one transport, so with one certificate or none.
type link struct {
	transport *sdk.Client
	wire      *worker.ClientWithResponses
}

func connect(address string, config *tls.Config) (*link, error) {
	transport, err := sdk.New(sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, TLS: config, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to the worker API: %w", err)
	}

	wire, err := worker.NewClientWithResponses(transport.URL(), worker.WithHTTPClient(transport))
	if err != nil {
		return nil, fmt.Errorf("connect to the worker API: %w", err)
	}

	return &link{transport: transport, wire: wire}, nil
}

// Join sends a join, with the token in its header.
func (l link) Join(ctx context.Context, message app.JoinMessage) (app.Issued, error) {
	var (
		body worker.JoinRequest
		none app.Issued
	)

	body.CertificateRequest = message.CertificateRequest.Reveal()
	body.Statement, body.LastingKey = message.Statement.Reveal(), message.LastingKey
	body.Name, body.Version = message.Name, message.Version
	body.Labels.Os, body.Labels.Architecture = message.OS, message.Architecture
	body.Labels.Hypervisor = message.Hypervisor

	reply, err := l.wire.JoinWorkerWithResponse(ctx, body, bearer(message.Token))
	if err != nil {
		return none, failed(err)
	}

	got := reply.JSON201
	if got == nil {
		return none, unexpected(reply.StatusCode())
	}

	return app.Issued{
		WorkerID: got.Worker.Id, Certificate: got.Certificate,
		TrustBundle: jsontext.Value(got.TrustBundle),
	}, nil
}

// Renew asks for a certificate. Without a statement, the link's certificate is
// the proof.
func (l link) Renew(ctx context.Context, request, statement spiffe.Secret) (app.Issued, error) {
	var (
		editors []worker.RequestEditorFn
		none    app.Issued
	)

	if statement.Reveal() != "" {
		editors = append(editors, bearer(statement))
	}

	reply, err := l.wire.RenewWorkerCertificateWithResponse(ctx,
		worker.RenewalRequest{CertificateRequest: request.Reveal()}, editors...)
	if err != nil {
		return none, failed(err)
	}

	got := reply.JSON200
	if got == nil {
		return none, unexpected(reply.StatusCode())
	}

	return app.Issued{
		WorkerID: "", Certificate: got.Certificate, TrustBundle: jsontext.Value(got.TrustBundle),
	}, nil
}

// Whoami asks who the link's certificate is.
func (l link) Whoami(ctx context.Context) (string, error) {
	reply, err := l.wire.GetWhoamiWithResponse(ctx)
	if err != nil {
		return "", failed(err)
	}

	if reply.JSON200 == nil {
		return "", unexpected(reply.StatusCode())
	}

	return reply.JSON200.Id, nil
}

// Do sends a request as [sdk.Client.Do] does, and marks the two answers that
// the session acts on.
func (l link) Do(request *http.Request) (*http.Response, error) {
	response, err := l.transport.Do(request)
	if err != nil {
		known := refusalOf(err)
		if errors.Is(known, workloads.ErrRemoved) || errors.Is(known, app.ErrCertificateRefused) {
			return nil, fmt.Errorf("%w: %w", known, err)
		}

		return nil, err
	}

	return response, nil
}

// Close closes the connections without a request.
func (l link) Close() { l.transport.CloseIdleConnections() }

func bearer(proof spiffe.Secret) worker.RequestEditorFn {
	return func(_ context.Context, request *http.Request) error {
		request.Header.Set("Authorization", "Bearer "+proof.Reveal())

		return nil
	}
}

// failed says what an error of a request means to a join and to a renewal. It
// has none of the server's text, which could repeat what was sent.
func failed(err error) error {
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		known := refusalOf(err)

		switch {
		case known != nil:
			return fmt.Errorf("%w (HTTP %d)", known, refused.Status)
		case refused.Status >= http.StatusInternalServerError:
			return fmt.Errorf("%w (HTTP %d)", app.ErrAskAgain, refused.Status)
		default:
			return unexpected(refused.Status)
		}
	}

	known := refusalOf(err)

	switch {
	case known != nil:
		return fmt.Errorf("%w: %w", known, err)
	case errors.Is(err, sdk.ErrUnreachable):
		return fmt.Errorf("%w: %w", app.ErrServerAway, err)
	default:
		return fmt.Errorf("%w: %w", app.ErrAnswerLost, err)
	}
}

// answeredRefusal returns what the server's answer says, or nil for a code and
// a status that mean nothing to a worker.
func answeredRefusal(refused *sdk.Error) error {
	for code, known := range map[string]struct {
		status int
		err    error
	}{
		"WorkerRemoved":      {http.StatusForbidden, workloads.ErrRemoved},
		"InvalidCertificate": {http.StatusUnauthorized, app.ErrCertificateRefused},
		"InvalidStatement":   {http.StatusUnauthorized, app.ErrStatementRefused},
		"StatementExpired":   {http.StatusUnauthorized, app.ErrStatementExpired},
		"InvalidToken":       {http.StatusUnauthorized, app.ErrTokenEnded},
		"WorkerTokenUsed":    {http.StatusUnauthorized, app.ErrTokenUsed},
		"NameInUse":          {http.StatusConflict, workloads.ErrNameInUse},
	} {
		if refused.Problem.Code == code && refused.Status == known.status {
			return known.err
		}
	}

	return nil
}

// refusalOf returns why a request was refused, or nil: by an answer of the
// server, by a check of the server's certificate, or by the server's end of the
// connection.
func refusalOf(err error) error {
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		return answeredRefusal(refused)
	}

	// Go has one reason for a certificate that isn't valid yet or not anymore.
	invalid, certificate := errors.AsType[x509.CertificateInvalidError](err)
	_, checked := errors.AsType[*spiffe.RefusalError](err)
	alert, remote := errors.AsType[*net.OpError](err)

	switch {
	case certificate && invalid.Reason == x509.Expired:
		return app.ErrClock
	case checked:
		return app.ErrWrongServer
	// An alert from the server, which refuses a certificate at the handshake.
	case remote && alert.Op == "remote error":
		return app.ErrCertificateRefused
	default:
		return nil
	}
}

func unexpected(status int) error {
	return fmt.Errorf("%w (HTTP %d)", errUnexpectedResponse, status)
}

// records is the worker's file as the use cases see it.
type records struct{ folder workerrecord.Folder }

func (r records) Read() (app.ServerRecord, error) {
	server, err := r.folder.Read()
	if errors.Is(err, workerrecord.ErrNoServer) {
		return app.ServerRecord{}, app.ErrNoServer
	}

	return app.ServerRecord(server), err
}

func (r records) Write(server app.ServerRecord) error {
	return r.folder.Write(workerrecord.Server(server))
}

func (r records) SetTrustBundle(bundle jsontext.Value) error {
	return r.folder.SetTrustBundle(bundle)
}

func (r records) Remove() error { return r.folder.Remove() }
