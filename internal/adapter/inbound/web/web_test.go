// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/web"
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

	listener, err := web.New(origin)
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
		"/", "/runs", "/api/v1/health", "/api/v1/secrets", "/assets/app.js")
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

	switch {
	case request.host != host || below && !slices.Equal(request.sites, []string{same}),
		slices.ContainsFunc(request.origins, func(value string) bool { return value != origin }):
		return http.StatusForbidden
	case below || strings.HasPrefix(request.path, "/assets/"):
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

// apiSource is the API's code, so that a route that a later change adds is in it.
func apiSource(t *testing.T) []byte {
	t.Helper()

	files, _ := filepath.Glob("../httpapi/*.go") // The test of the list fails if it finds none.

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

// The page comes from the web app. It loads its files from here, and a browser may keep them.
func TestApp(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("a Windows computer can't build the web app yet")
	}

	listener := listen(t)
	send := func(method, path string) *httptest.ResponseRecorder {
		return ask(t.Context(), listener, sent{method, path, host, nil, nil})
	}
	page := send(http.MethodGet, "/").Body.String()

	// The policy refuses a script or a style inside the page.
	if regexp.MustCompile(`<style|style=|<script[^>]*>[^<]`).MatchString(page) {
		t.Error("a script or a style inside the page:", page)
	}

	for ending, kind := range map[string]string{"js": "text/javascript", "css": "text/css"} {
		link := regexp.MustCompile(`"(/assets/[^"]*\.` + ending + `)"`).FindStringSubmatch(page)
		if link == nil {
			t.Fatalf("the page loads no %s: %s", kind, page)
		}

		answer := send(http.MethodGet, link[1])
		if answer.Code != http.StatusOK || answer.Body.Len() == 0 ||
			answer.Header().Get("Content-Type") != kind+"; charset=utf-8" ||
			answer.Header().Get("Cache-Control") != "max-age=31536000, immutable" {
			t.Errorf("%s: %d %v", link[1], answer.Code, answer.Header())
		}

		if code := send(http.MethodPost, link[1]).Code; code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", link[1], code)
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
