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

// ran begins the answer of each handler that a test registers, so that an answer without
// it shows that no handler ran.
const ran = "ran "

// The patterns on the closed list.
const (
	healthRoute  = "GET /api/v1/system/health"
	versionRoute = "GET /api/v1/system/version"
)

// listen returns the listener with the web app that Bazel built, and a handler for each
// route on the closed list.
func listen(t *testing.T) http.Handler {
	t.Helper()

	routes := site.NewRoutes()

	for _, pattern := range []string{healthRoute, versionRoute} {
		err := routes.Handle(pattern, http.HandlerFunc(
			func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(ran + pattern))
			},
		))
		if err != nil {
			t.Error(err)
		}
	}

	listener, err := site.New(origin, routes)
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
