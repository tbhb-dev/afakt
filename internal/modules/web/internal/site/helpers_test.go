// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/web/internal/site"
)

const (
	origin = "http://afakt.localhost:8082"
	host   = "afakt.localhost:8082"
	same   = "same-origin"
)

// sent is what a request holds. A header without a value is left out.
type sent struct {
	method, path, host string
	origins, sites     []string
}

// listen returns the listener with the web app that Bazel built.
func listen(t *testing.T) http.Handler {
	t.Helper()

	listener, err := site.New(origin)
	if err != nil {
		t.Error(err)

		return http.NotFoundHandler()
	}

	return listener
}

// ask sends one request to the listener.
func ask(ctx context.Context, listener http.Handler, request sent) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, request.method, "/", nil)
	req.URL.Path, req.Host = request.path, request.host
	req.Header = http.Header{"Origin": request.origins, "Sec-Fetch-Site": request.sites}
	answer := httptest.NewRecorder()
	listener.ServeHTTP(answer, req)

	return answer
}
