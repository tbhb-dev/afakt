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
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	// MaxAnswer is the most bytes of an answer. The contract allows 32 credentials of
	// 32768 characters each, and even with JSON escapes such an answer fits.
	MaxAnswer = 8 << 20

	// The first wait after a request that another try can get past. Each one that
	// follows is twice as long, up to the longest.
	firstPause, longestPause = 500 * time.Millisecond, 2 * time.Second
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
	transport *sdk.Client
	wire      *workload.Client
	bundle    spiffe.Bundle // From the worker. It checks the server, and what the server signs.
}

// New returns the client for what a worker gave. It opens no connection.
func New(access handover.Access) (*Client, error) {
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

	return &Client{transport: transport, wire: wire, bundle: bundle}, nil
}

// Close closes the connection.
func (c *Client) Close() { c.transport.CloseIdleConnections() }

// Credentials returns the server's answer with the credentials of the instance's
// workload, whose body the caller closes. While the server is away, or says to try
// again, it asks again until ctx ends.
func (c *Client) Credentials(ctx context.Context, instanceID string) (*http.Response, error) {
	return send(ctx, false, func() (*http.Response, error) {
		return c.wire.GetInstanceCredentials(ctx, instanceID)
	})
}

// Certificate makes a new key, and has the server sign a certificate of the
// workload with this ID for it. It takes only a certificate that an authority of
// the trust bundle signed, for that key, with exactly the workload's ID. It returns
// the certificate in DER, and the key in the DER of PKCS #8. While the server is
// away, or answers with a 5xx, it asks again until ctx ends.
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

	answer, err := c.sign(ctx, request)
	if err != nil {
		return nil, none, err
	}

	certificate, err := spiffe.Issued(answer, c.bundle, wanted, key)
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

// sign sends the certificate request, and returns the certificate of the answer in PEM.
func (c *Client) sign(ctx context.Context, request spiffe.Secret) (string, error) {
	var body workload.TokenRequest

	body.CertificateRequest = new(workload.CertificateRequest(request.Reveal()))

	var data []byte

	// The body is read in the try, so that an answer that's cut off counts as none.
	answer, err := send(ctx, true, func() (*http.Response, error) {
		answer, err := c.wire.IssueWorkloadTokens(ctx, body)
		if err != nil {
			return nil, err
		}

		data, err = io.ReadAll(answer.Body)
		if err != nil {
			return nil, errors.Join(err, answer.Body.Close())
		}

		return answer, nil
	})
	if err != nil {
		return "", err
	}

	_ = answer.Body.Close()

	var got workload.TokenAnswer

	err = json.Unmarshal(data, &got)
	if err != nil || got.Certificate == nil {
		return "", ErrIssued
	}

	return *got.Certificate, nil
}

// send asks with ask, and again after a failure that another try can get past,
// until ctx ends. With anyFault, that's also every answer with a 5xx.
func send(
	ctx context.Context, anyFault bool, ask func() (*http.Response, error),
) (*http.Response, error) {
	for pause := firstPause; ; pause = min(2*pause, longestPause) {
		answer, err := ask()
		if err == nil {
			return answer, nil
		}

		failed := reasonOf(err)
		failed.passes = failed.passes || anyFault && failed.status >= http.StatusInternalServerError

		// The cause of a context that ended says more than the request's own error.
		cause := context.Cause(ctx)
		if cause == nil && failed.passes {
			select {
			case <-ctx.Done():
				cause = context.Cause(ctx)
			case <-time.After(pause):
				continue
			}
		}

		if cause != nil {
			return nil, fmt.Errorf("%w: %w", failed.why, cause)
		}

		return nil, failed.why
	}
}

// failure is why a request failed, in our own words.
type failure struct {
	why    error
	passes bool // Another try can get past it.
	status int  // Of the server's answer, or 0 without one.
}

// reasonOf says why a request failed. The server's text and the transport's error stay
// out, because they can quote what was sent or answered.
func reasonOf(err error) failure {
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		why := fmt.Errorf("%w (HTTP %d)", ErrRefused, refused.Status)

		switch refused.Status {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return failure{why, true, refused.Status}
		default:
			return failure{why, false, refused.Status}
		}
	}

	if _, checked := errors.AsType[*spiffe.RefusalError](err); checked {
		return failure{ErrWrongServer, false, 0}
	}

	if errors.Is(err, sdk.ErrAnswerTooLarge) {
		return failure{errTooLarge, false, 0}
	}

	return failure{ErrAway, true, 0}
}
