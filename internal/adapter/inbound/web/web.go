// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web

import (
	"net/http"
	"slices"
	"strings"
)

// All that a page from here may load is what this listener sends.
const policy = "default-src 'self'; object-src 'none'; base-uri 'none'; " +
	"frame-ancestors 'none'; form-action 'self'"

// Routes is the closed list of the API's routes that the listener answers, each with its
// handler. It answers only GET on them, without a sign-in. A new one needs its own
// security review.
func Routes(health, version http.Handler) map[string]http.Handler {
	return map[string]http.Handler{"/api/v1/health": health, "/api/v1/version": version}
}

// New returns what makes the handler of the web listener from the handlers of its open
// routes. Browsers reach the listener at origin, such as https://afakt.example.com.
//
// The checks of each request keep other pages in the same browser out. A program can
// write any header, so only the listener's address keeps programs out.
//
// An error means that Bazel built a program with a web app that nobody can read.
func New(origin string) (func(health, version http.Handler) http.Handler, error) {
	app, err := open(built)
	if err != nil {
		return nil, err
	}

	_, host, _ := strings.Cut(origin, "://")

	return func(health, version http.Handler) http.Handler {
		routes := Routes(health, version)

		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			api := strings.HasPrefix(request.URL.Path, "/api/")
			setHeaders(writer.Header(), api)

			if refusal := refuse(request, host, origin, api); refusal != "" {
				http.Error(writer, refusal, http.StatusForbidden)

				return
			}

			app.answer(writer, request, routes[request.URL.Path])
		})
	}, nil
}

// answer answers a request that passed the checks. route is nil unless the path is open.
func (s site) answer(writer http.ResponseWriter, request *http.Request, route http.Handler) {
	path := request.URL.Path
	asset, found := s.assets[path]
	below := strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/assets/")

	switch {
	case !found && route == nil && below:
		http.NotFound(writer, request)
	case request.Method != http.MethodGet:
		writer.Header().Set("Allow", http.MethodGet)
		http.Error(writer, "this address only answers GET", http.StatusMethodNotAllowed)
	case route != nil:
		route.ServeHTTP(writer, request)
	case found:
		writer.Header().Set("Content-Type", contentType(path))
		// Another version of this file gets another name, so a browser can keep it.
		writer.Header().Set("Cache-Control", "max-age=31536000, immutable")
		_, _ = writer.Write(asset)
	default:
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write(s.page)
	}
}

// setHeaders sets the headers of every answer. None of them lets another site read one.
func setHeaders(header http.Header, api bool) {
	header.Set("Content-Security-Policy", policy)
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")

	if api {
		header.Set("Cache-Control", "no-store")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
}

// refuse returns why the listener doesn't answer request, or nothing.
func refuse(request *http.Request, host, origin string, api bool) string {
	other := func(value string) bool { return value != origin }

	switch {
	// Against DNS rebinding, where a page points its own name at this address.
	case request.Host != host:
		return "this server doesn't answer for that host"
	case slices.ContainsFunc(request.Header.Values("Origin"), other):
		return "this server doesn't answer pages of that origin"
	// A page on another port of this computer is same-site, so only same-origin passes.
	case api && !slices.Equal(request.Header.Values("Sec-Fetch-Site"), []string{"same-origin"}):
		return "the API here only answers this server's own page"
	default:
		return ""
	}
}
