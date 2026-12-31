// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workloadapi is the client of the server's workload API that the supervisor of
// an instance uses, with the token that its worker gave it.
//
// It speaks HTTP/2 over TLS, and sends nothing to a server unless its certificate is
// from the authority in the trust bundle and has the server's own ID. It follows no
// redirect, takes no proxy from its environment, and trusts none of the system's
// certificate authorities. No error of it quotes the token, an answer, or an address.
package workloadapi

import (
	"context"
	"crypto/x509"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/retry"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	// MaxAnswer is the most bytes of an answer. The contract allows 32 credentials of
	// 32768 characters each, and even with JSON escapes such an answer fits.
	MaxAnswer = 8 << 20

	// The time for all tries of one request and the waits between them. It covers a
	// restart of the server.
	credentialsLimit = 2 * time.Minute
	// More tries than fit into that time, so that the time ends them and not their
	// number: after the first few, each wait is seconds long.
	credentialsTries = 100
)

var (
	// ErrRefused means that the server answered, and gave nothing.
	ErrRefused = errors.New("the server refused the request of the workload API")
	// ErrWrongServer means that a TLS handshake showed that the other end isn't the
	// server, so it got no request.
	ErrWrongServer = errors.New("the workload API showed a certificate that isn't the server's")
	// ErrAway means that no whole answer came.
	ErrAway = errors.New("the server doesn't answer on the workload API")
	// ErrIssued means that the server's answer to a certificate request has no
	// certificate that passes the check of [spiffe.Issued].
	ErrIssued = errors.New("the server's answer to the certificate request has no " +
		"certificate of this workload for its key")

	errAccess   = errors.New("the worker's document names no server that can be checked")
	errTooLarge = errors.New("the answer of the workload API is over the size limit")
)

// Client sends requests to the workload API with one token.
type Client struct {
	bundle    spiffe.Bundle
	transport *sdk.Client
	wire      *workload.Client
	reporter  faults.Reporter
}

// New returns the client for what a worker gave. It opens no connection. reporter
// gets the faults that requests meet, and nil drops them.
func New(access handover.Access, reporter faults.Reporter) (*Client, error) {
	// What no later try could get past ends here. sdk.New below refuses an address
	// that isn't https.
	origin, err := url.Parse(access.Origin)
	if err != nil || origin.Hostname() == "" || access.Token.Reveal() == "" {
		return nil, errAccess
	}

	var bundle spiffe.Bundle

	domain, err := spiffe.ParseTrustDomain(access.TrustDomain)
	if err == nil {
		bundle, err = spiffe.ParseBundle(domain, access.TrustBundle)
	}

	if err != nil {
		return nil, errAccess
	}

	transport, err := sdk.New(sdk.Config{
		Address: access.Origin, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: MaxAnswer,
		// A supervisor has no certificate to show.
		TLS: spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, nil),
	})
	if err != nil {
		return nil, errAccess
	}

	wire, err := workload.NewClient(transport.URL(), workload.WithHTTPClient(transport),
		workload.WithRequestEditorFn(func(_ context.Context, request *http.Request) error {
			request.Header.Set("Authorization", "Bearer "+access.Token.Reveal())

			return nil
		}))
	if err != nil {
		return nil, errAccess
	}

	return &Client{bundle: bundle, transport: transport, wire: wire, reporter: reporter}, nil
}

// Bundle returns the trust bundle that the server has to prove itself with.
func (c *Client) Bundle() spiffe.Bundle { return c.bundle }

// Close closes the connection.
func (c *Client) Close() { c.transport.CloseIdleConnections() }

// Credentials returns the server's answer with the credentials of the instance's
// workload, whose body the caller closes. While the server is away, or answers 502,
// 503, or 504, it asks again for up to two minutes. An earlier deadline of ctx ends it
// sooner, and a caller that cancels ctx gets [context.Canceled].
func (c *Client) Credentials(ctx context.Context, instanceID string) (*http.Response, error) {
	return c.send(ctx, "workloadapi.credentials", instanceID,
		func(ctx context.Context) (*http.Response, error) {
			return c.wire.GetInstanceCredentials(ctx, instanceID, nil)
		})
}

// RecordWorkspace tells the server what the workspace of the instance's workload
// started with. The server keeps the first answer, so it sends again as
// [Client.Credentials] does.
func (c *Client) RecordWorkspace(
	ctx context.Context, instanceID string, status workload.InstanceWorkspace,
) error {
	answer, err := c.send(ctx, "workloadapi.workspace", instanceID,
		func(ctx context.Context) (*http.Response, error) {
			return c.wire.RecordInstanceWorkspace(ctx, instanceID, status)
		})
	if err != nil {
		return err
	}

	// Every status but 2xx is an error of the request already.
	return errors.Join(answer.Body.Close())
}

// Certificate makes a new key, and has the server sign a certificate of the
// workload with this ID for it. It takes only a certificate that an authority of
// the trust bundle signed, for that key, with exactly the workload's ID. It returns
// the certificate in DER, and the key in the DER of PKCS #8. While the server is
// away, or answers with a 5xx, it asks again for up to two minutes. An earlier
// deadline of ctx ends it sooner, and a caller that cancels ctx gets
// [context.Canceled].
func (c *Client) Certificate(
	ctx context.Context, workloadID string,
) ([]byte, handover.Key, error) {
	var none handover.Key

	wanted, errID := spiffe.WorkloadID(c.bundle.TrustDomain(), workloadID)
	key, request, errKey := spiffe.NewRequest()

	err := errors.Join(errID, errKey)
	if err != nil {
		return nil, none, fmt.Errorf("ask for the workload's certificate: %w", err)
	}

	answer, err := c.sign(ctx, workloadID, request)
	if err != nil {
		return nil, none, err
	}

	certificate, err := spiffe.Issued(answer, c.bundle, wanted, key)
	// A cause is the text of a parser or a library, which can quote the certificate.
	if errors.Unwrap(err) != nil {
		return nil, none, fmt.Errorf("%w: the certificate can't be read", ErrIssued)
	}

	if err != nil {
		return nil, none, fmt.Errorf("%w: %w", ErrIssued, err)
	}

	private, err := x509.MarshalPKCS8PrivateKey(key.Reveal())
	if err != nil {
		return nil, none, ErrIssued // The error could have a part of the key.
	}

	defer clear(private)

	return certificate, handover.NewKey(private), nil
}

// ModelToken asks for a token for models, with one try. It returns the status and the body of the server's answer,
// also of a refusal, which comes with [ErrRefused]. Without an answer, the status is 0.
func (c *Client) ModelToken(ctx context.Context) (int, []byte, error) {
	response, err := c.wire.IssueWorkloadTokens(ctx, workload.TokenRequest{
		Audiences: &[]workload.Audience{workload.AudienceLlm}, CertificateRequest: nil,
	})
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		return refused.Status, refused.Body, reasonOf(err)
	}

	if err != nil {
		return 0, nil, reasonOf(err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil, reasonOf(err)
	}

	return response.StatusCode, body, nil
}

// send is one request with its tries.
func (c *Client) send(
	ctx context.Context, operation, instanceID string,
	call func(context.Context) (*http.Response, error),
) (*http.Response, error) {
	var answer *http.Response

	limits := retry.Options{
		Operation: operation,
		Subject:   instanceID,
		Limit:     credentialsLimit,
		Tries:     credentialsTries,
		Again:     []faults.FailureMode{workloadfaults.CredentialDeliveryBreaks()},
		Reporter:  c.reporter,
	}

	err := retry.Retry(ctx, limits, func(ctx context.Context) error {
		response, err := call(ctx)
		if err != nil {
			return reasonOf(err)
		}

		answer = response

		// The SDK has read a JSON answer whole by now, up to MaxAnswer, and closing that
		// does nothing. So the body stays readable after this, and after Retry has ended
		// the context of the try.
		return errors.Join(response.Body.Close())
	})
	// The cause of a context that ended says more than the last try's error.
	if err != nil && ctx.Err() != nil && !errors.Is(err, context.Cause(ctx)) {
		err = fmt.Errorf("%w: %w", err, context.Cause(ctx))
	}

	return answer, err
}

// sign sends the certificate request, and returns the certificate of the answer in PEM.
func (c *Client) sign(
	ctx context.Context, workloadID string, request spiffe.Secret,
) (string, error) {
	var body workload.TokenRequest

	body.CertificateRequest = new(workload.CertificateRequest(request.Reveal()))

	var data []byte

	limits := retry.Options{
		Operation: "workloadapi.certificate",
		Subject:   workloadID,
		Limit:     credentialsLimit,
		Tries:     credentialsTries,
		Again:     []faults.FailureMode{workloadfaults.CredentialDeliveryBreaks()},
		Reporter:  c.reporter,
	}

	// The body is read in the try, so that an answer that's cut off counts as none.
	err := retry.Retry(ctx, limits, func(ctx context.Context) error {
		response, err := c.wire.IssueWorkloadTokens(ctx, body)
		if err != nil {
			return certificateReasonOf(err)
		}

		read, err := io.ReadAll(response.Body)

		err = errors.Join(err, response.Body.Close())
		if err != nil {
			return reasonOf(err)
		}

		data = read

		return nil
	})
	// The cause of a context that ended says more than the last try's error.
	if err != nil && ctx.Err() != nil && !errors.Is(err, context.Cause(ctx)) {
		err = fmt.Errorf("%w: %w", err, context.Cause(ctx))
	}

	if err != nil {
		return "", err
	}

	var got workload.TokenAnswer

	err = json.Unmarshal(data, &got)
	if err != nil || got.Certificate == nil {
		return "", ErrIssued
	}

	return *got.Certificate, nil
}

// certificateReasonOf turns any 5xx into a fault that another try can get past,
// because the server can answer 500 while it can't sign.
func certificateReasonOf(err error) error {
	failed := reasonOf(err)

	refused, ok := errors.AsType[*sdk.Error](err)
	if ok && refused.Status >= http.StatusInternalServerError {
		return faults.Wrap(workloadfaults.CredentialDeliveryBreaks(), "", failed)
	}

	return failed
}

// reasonOf says why a request failed, in our own words. The server's text and the
// transport's error stay out, because they can quote what was sent or answered. Only
// a failure that another try can get past names a fault.
func reasonOf(err error) error {
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		why := fmt.Errorf("%w (HTTP %d)", ErrRefused, refused.Status)

		switch refused.Status {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return faults.Wrap(workloadfaults.CredentialDeliveryBreaks(), "", why)
		default:
			return why
		}
	}

	if _, checked := errors.AsType[*spiffe.RefusalError](err); checked {
		return ErrWrongServer
	}

	if errors.Is(err, sdk.ErrAnswerTooLarge) {
		return errTooLarge
	}

	return faults.Wrap(workloadfaults.CredentialDeliveryBreaks(), "", ErrAway)
}
