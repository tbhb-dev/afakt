// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/web/internal/site"
)

// patterns draws a pattern, on the closed list or close to it.
func patterns() *rapid.Generator[string] {
	return rapid.SampledFrom([]string{
		healthRoute, versionRoute,
		"HEAD /api/v1/system/health", "POST /api/v1/system/version",
		"/api/v1/system/health", "GET /api/v1/system/health/", "GET /api/v1/system/{id}",
		"GET /api/v1/system/", "GET /api/v1/", "GET /api/v1/health", "GET /api/v1/secrets",
		"GET  /api/v1/system/health", "",
	})
}

// The registry takes a route on the closed list once, and nothing after Close.
func TestRegistry(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		routes, taken, closed := site.NewRoutes(), map[string]bool{}, false

		run.Repeat(map[string]func(*rapid.T){
			"handle": func(run *rapid.T) {
				pattern := patterns().Draw(run, "pattern")
				want := !closed && !taken[pattern] &&
					(pattern == healthRoute || pattern == versionRoute)

				err := routes.Handle(pattern, http.NotFoundHandler())
				if (err == nil) != want {
					run.Fatalf("%q: %v, want it taken: %t", pattern, err, want)
				}

				if err != nil && !strings.Contains(err.Error(), pattern) {
					run.Fatalf("%q: the error doesn't name it: %v", pattern, err)
				}

				taken[pattern] = taken[pattern] || err == nil
			},
			"close": func(*rapid.T) { routes.Close(); closed = true },
		})
	})
}

// A route without a handler takes one later, and until then it's a 404 like any other path.
func TestRouteWithoutHandler(t *testing.T) {
	t.Parallel()

	routes := site.NewRoutes()

	listener, err := site.New(origin, routes)
	if err != nil || listener == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	const path = "/api/v1/system/health"

	err = routes.Handle("GET "+path, nil)
	if err == nil {
		t.Error("a route without a handler")
	}

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		request := sent{method, path, host, nil, []string{same}}

		if code := ask(t.Context(), listener, request).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", method, code)
		}
	}
}

// paths draws a path as a request can write it: an open route's, with what a router could
// clean, decode, or redirect in place of some of its parts.
func paths() *rapid.Generator[string] {
	usually := func(right string, others ...string) *rapid.Generator[string] {
		return rapid.OneOf(rapid.Just(right), rapid.Just(right), rapid.SampledFrom(others))
	}
	slash := usually("/", "//", "%2F", "/./", "/x/../", "/x/%2e%2e/")

	return rapid.Custom(func(run *rapid.T) string {
		var path strings.Builder

		for _, part := range []*rapid.Generator[string]{
			usually("api", "%61pi", "Api"),
			usually("v1", "v2", ""),
			usually("system", "syste%6D", "system;x"),
			rapid.OneOf(usually("health", "%68ealth", "secrets"), rapid.Just("version")),
		} {
			path.WriteString(slash.Draw(run, "slash"))
			path.WriteString(part.Draw(run, "part"))
		}

		path.WriteString(usually("", "/", "/.", "%2F", "/..").Draw(run, "end"))

		// The request's target has to begin with a slash.
		return "/" + strings.TrimPrefix(path.String(), "/")
	})
}

// Only the exact path of a route reaches its handler: nothing that a router would clean,
// decode, or redirect.
func TestOnlyTheExactPath(t *testing.T) {
	t.Parallel()

	listener := listen(t)

	rapid.Check(t, func(run *rapid.T) {
		path := paths().Draw(run, "path")
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"http://"+host+path, nil)
		request.Header.Set("Sec-Fetch-Site", same)

		answer := httptest.NewRecorder()
		listener.ServeHTTP(answer, request)

		runs := strings.HasPrefix(answer.Body.String(), ran)
		if runs != open(path) {
			run.Fatalf("%s: a handler ran: %t (%d)", path, runs, answer.Code)
		}

		if answer.Code >= http.StatusMultipleChoices && answer.Code < http.StatusBadRequest {
			run.Fatalf("%s: redirected with %d", path, answer.Code)
		}
	})
}
