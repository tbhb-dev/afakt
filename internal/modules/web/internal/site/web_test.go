// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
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
		"/", "/runs", "/api/v1/system/health", "/api/v1/system/version", "/api/v1/health",
		"/api/v1/secrets", "/assets/app.js")
	all = cross(all, func(to *sent, v string) { to.host = v },
		host, "", "evil.example:8082", "127.0.0.1:8082", "localhost:8082")
	all = cross(all, func(to *sent, v []string) { to.origins = v },
		nil, list(origin), list(""), list("null"), list("http://evil.example"),
		list("http://afakt.localhost:3000"), list(origin, "http://evil.example"))

	return cross(all, func(to *sent, v []string) { to.sites = v }, nil, list(same), list(""),
		list("same-site"), list("cross-site"), list("none"), list(same, "same-site"))
}

// open says whether path is a route on the closed list.
func open(path string) bool {
	return path == "/api/v1/system/health" || path == "/api/v1/system/version"
}

// model is the table of checks and routes: the status that a request gets.
func model(request sent) int {
	below := strings.HasPrefix(request.path, "/api/")

	switch {
	case request.host != host || below && !slices.Equal(request.sites, []string{same}),
		slices.ContainsFunc(request.origins, func(value string) bool { return value != origin }):
		return http.StatusForbidden
	case !open(request.path) && (below || strings.HasPrefix(request.path, "/assets/")):
		return http.StatusNotFound
	case request.method != http.MethodGet:
		return http.StatusMethodNotAllowed
	default:
		return http.StatusOK
	}
}

// Every request gets the answer of the model, with the headers. A handler runs only for a
// GET of its route that passed every check.
func TestEveryRequest(t *testing.T) {
	t.Parallel()

	listener := listen(t)

	for _, request := range every() {
		answer := ask(t.Context(), listener, request)
		if status := model(request); answer.Code != status {
			t.Fatalf("%q: %d, want %d", request, answer.Code, status)
		}

		checkRoute(t, request, answer)
		checkHeaders(t, request, answer)
	}
}

// checkRoute fails unless the handler of a route ran just for the answers that it gave,
// and a 405 names GET.
func checkRoute(t *testing.T, request sent, answer *httptest.ResponseRecorder) {
	t.Helper()

	body := answer.Body.String()
	runs := strings.HasPrefix(body, ran)

	if runs != (answer.Code == http.StatusOK && open(request.path)) ||
		runs && body != ran+"GET "+request.path {
		t.Fatalf("%q: a handler ran: %t %q", request, runs, body)
	}

	if answer.Code == http.StatusMethodNotAllowed && answer.Header().Get("Allow") != "GET" {
		t.Fatalf("%q: Allow is %q", request, answer.Header().Get("Allow"))
	}
}

// checkHeaders fails unless answer has the headers of every answer.
func checkHeaders(t *testing.T, request sent, answer *httptest.ResponseRecorder) {
	t.Helper()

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

// apiSource is the API's code, so that a route that a later change adds is in it.
func apiSource(t *testing.T) []byte {
	t.Helper()

	// The test of the list fails if it finds none.
	files, _ := filepath.Glob("../../../../adapter/inbound/httpapi/*.go")

	var source []byte

	for _, file := range files {
		data, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasSuffix(file, "_test.go") {
			source = append(source, data...)
		}
	}

	return source
}

// Each route of the API gets a request that passes every check, so that only the closed list
// is left to refuse it: 404 below /api/, and elsewhere the page or 405.
func TestEveryAPIRoute(t *testing.T) {
	t.Parallel()

	source := apiSource(t)
	// A pattern has to be one literal, or this test couldn't see it.
	computed := regexp.MustCompile(`(?:Handle|HandleFunc|handle|uid\))\(\s*(\w+|"[^"]*"\s*\+)`)
	for _, call := range computed.FindAllSubmatch(source, -1) {
		if string(call[1]) != "pattern" {
			t.Errorf("a route with a pattern that isn't one literal: %s", call[0])
		}
	}

	literal := regexp.MustCompile(`"(?:(?:GET|POST|PUT|PATCH|DELETE) )?/[^" ]*"`)
	patterns := literal.FindAllString(string(source), -1)

	if !slices.Contains(patterns, `"POST /api/v1/secrets"`) {
		t.Fatal("the list of routes lacks one that the API has", patterns)
	}

	refusesRoutes(t, patterns)
}

func refusesRoutes(t *testing.T, patterns []string) {
	t.Helper()

	listener := listen(t)
	send := func(method, path string) *httptest.ResponseRecorder {
		return ask(t.Context(), listener, sent{method, path, host, nil, []string{same}})
	}
	page := send(http.MethodGet, "/").Body.String()

	for _, pattern := range patterns {
		method, path, named := strings.Cut(strings.Trim(pattern, `"`), " ")
		if !named {
			method, path = http.MethodGet, method
		}

		answer := send(method, regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(path, "x"))
		closed := answer.Code == http.StatusMethodNotAllowed

		switch {
		case strings.HasPrefix(path, "/api/"):
			closed = answer.Code == http.StatusNotFound
		case method == http.MethodGet:
			closed = answer.Body.String() == page
		}

		if !closed {
			t.Errorf("%s: %d %s", pattern, answer.Code, answer.Body)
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
