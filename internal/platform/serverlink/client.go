// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/textproto"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// ErrUnavailable is the error for a request that didn't get an answer from the server: it can't be reached, there's no
// usable token, or it refused the token. A caller answers it with 503 and Retry-After: 1. The request's body is gone,
// so only whoever made the request can send it again.
var ErrUnavailable = errors.New("the afakt server can't answer now")

const (
	authorization = "Authorization"
	// gatewayError marks the errors of the server's own model gateway, so that a model provider's 401 isn't taken for
	// a refusal of the proxy's token.
	gatewayError = "Afakt-Llm-Gateway-Error"
)

// Client returns the client of one service of the server. It sends each request to the server's own address, whatever
// the request's address says, with the service's token in place of any Authorization header. It follows no redirect.
func (l *Link) Client(service spiffe.Service) http.RoundTripper {
	return client{link: l, service: service}
}

type client struct {
	link    *Link
	service spiffe.Service
}

// RoundTrip sends the request to the server. It waits for 5 seconds at most for a connection and a usable token.
func (c client) RoundTrip(request *http.Request) (*http.Response, error) {
	with, err := c.link.acquire(request.Context(), c.service)
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}

		return nil, err
	}

	response, err := with.client.RoundTrip(addressed(request, with))
	if err != nil {
		c.link.lose(with.client)

		if request.Context().Err() != nil {
			return nil, fmt.Errorf("send to the server: %w", context.Cause(request.Context()))
		}

		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	if response.StatusCode == http.StatusUnauthorized && c.ours(response.Header) {
		_ = response.Body.Close()

		c.link.refuse(with.set, c.service)

		return nil, fmt.Errorf("%w: it refused the token", ErrUnavailable)
	}

	return response, nil
}

// ours says whether a 401 is the server's own answer to the proxy's token. Only the model route also passes on what
// somebody else answered.
func (c client) ours(header http.Header) bool {
	return c.service != spiffe.ServiceLLM || header.Get(gatewayError) != ""
}

// addressed is a copy of the request that goes to the server, with the token. Nothing of the request chooses either.
func addressed(request *http.Request, with use) *http.Request {
	// The copy keeps the path and the query. Nothing else of its address chooses where it goes.
	sent := request.Clone(request.Context())
	sent.URL.Scheme, sent.URL.Host, sent.URL.User, sent.URL.Opaque = "https", with.set.host, nil, ""

	if sent.URL.Path == "" {
		sent.URL.Path = "/"
	}

	sent.Host = with.set.host
	if sent.Header == nil {
		sent.Header = http.Header{}
	}

	drop(sent.Header)
	drop(sent.Trailer)
	sent.Header.Set(authorization, "Bearer "+with.token.Reveal())

	return sent
}

// drop removes every Authorization header, however its name is written.
func drop(header http.Header) {
	for name := range header {
		if textproto.CanonicalMIMEHeaderKey(name) == authorization {
			delete(header, name)
		}
	}
}
