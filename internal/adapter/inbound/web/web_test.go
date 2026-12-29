// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// cross returns each of requests with each of values.
func cross[T any](requests []sent, set func(*sent, T), values ...T) []sent {
	all := make([]sent, 0, len(requests)*len(values))

	for _, request := range requests {
		for _, value := range values {
			set(&request, value)
			all = append(all, request)
		}
	}

	return all
}

// every returns each mix of right, wrong, and missing values.
func every() []sent {
	list := func(values ...string) []string { return values }
	all := cross(make([]sent, 1), func(to *sent, v string) { to.method = v }, "GET", "HEAD", "POST")
	all = cross(all, func(to *sent, v string) { to.path = v },
		"/", "/runs", "/api/v1/health", "/api/v1/version", "/api/v1/secrets", "/assets/app.js")
	all = cross(all, func(to *sent, v string) { to.host = v },
		host, "", "evil.example:8082", "127.0.0.1:8082", "localhost:8082")
	all = cross(all, func(to *sent, v []string) { to.origins = v },
		nil, list(origin), list(""), list("null"), list("http://evil.example"),
		list("http://afakt.localhost:3000"), list(origin, "http://evil.example"))

	return cross(all, func(to *sent, v []string) { to.sites = v }, nil, list(same), list(""),
		list("same-site"), list("cross-site"), list("none"), list(same, "same-site"))
}

// model is the table of checks and routes: the status that a request gets.
func model(request sent) int {
	below := strings.HasPrefix(request.path, "/api/")
	open := request.path == "/api/v1/health" || request.path == "/api/v1/version"

	switch {
	case request.host != host || below && !slices.Equal(request.sites, []string{same}),
		slices.ContainsFunc(request.origins, func(value string) bool { return value != origin }):
		return http.StatusForbidden
	case !open && (below || strings.HasPrefix(request.path, "/assets/")):
		return http.StatusNotFound
	case request.method != http.MethodGet:
		return http.StatusMethodNotAllowed
	default:
		return http.StatusOK
	}
}

// Every request gets the answer of the model, with the headers.
func TestEveryRequest(t *testing.T) {
	t.Parallel()

	listener := listen(t)

	for _, request := range every() {
		answer := ask(t.Context(), listener, request)
		if status := model(request); answer.Code != status {
			t.Fatalf("%q: %d, want %d", request, answer.Code, status)
		}

		cache := "no-cache"
		if strings.HasPrefix(request.path, "/api/") {
			cache = "no-store"
		}

		for name, want := range map[string]string{
			"Content-Security-Policy": "default-src 'self'; object-src 'none'; " +
				"base-uri 'none'; frame-ancestors 'none'; form-action 'self'",
			"Cross-Origin-Opener-Policy": same, "Cross-Origin-Resource-Policy": same,
			"Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff",
			"Cache-Control": cache, "Access-Control-Allow-Origin": "",
		} {
			if got := answer.Header().Get(name); got != want {
				t.Fatalf("%q: %s is %q, want %q", request, name, got, want)
			}
		}
	}
}

// A name that isn't in the app never gets the page.
func TestNoSuchFile(t *testing.T) {
	t.Parallel()

	listener := listen(t)

	for _, name := range []string{"", "nobody.js", "../index.html", "%2e%2e/index.html", "/index.html"} {
		request := sent{http.MethodGet, "/assets/" + name, host, nil, nil}

		if code := ask(t.Context(), listener, request).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", request.path, code)
		}
	}
}
