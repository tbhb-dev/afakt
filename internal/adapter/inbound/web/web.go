// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	_ "embed" // For the page.
)

// All that a page from here may load is what this listener sends.
const policy = "default-src 'self'; object-src 'none'; base-uri 'none'; " +
	"frame-ancestors 'none'; form-action 'self'"

const healthPath = "/api/v1/health"

// fresh is how long an answer of the health route counts for other requests.
const fresh = time.Second

//go:embed page.html
var page []byte

// New returns the handler of the web listener. Browsers reach it at origin, such as
// https://afakt.example.com. health answers GET /api/v1/health.
//
// The checks of each request keep other pages in the same browser out. A program can
// write any header, so only the listener's address keeps programs out.
func New(origin string, health http.Handler) http.Handler {
	_, host, _ := strings.Cut(origin, "://")
	cached := new(reused)
	cached.next = health

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		api := strings.HasPrefix(request.URL.Path, "/api/")
		setHeaders(writer.Header(), api)

		if refusal := refuse(request, host, origin, api); refusal != "" {
			http.Error(writer, refusal, http.StatusForbidden)

			return
		}

		known := request.URL.Path == healthPath

		switch {
		case !known && (api || strings.HasPrefix(request.URL.Path, "/assets/")):
			http.NotFound(writer, request)
		case request.Method != http.MethodGet:
			writer.Header().Set("Allow", http.MethodGet)
			http.Error(writer, "this address only answers GET", http.StatusMethodNotAllowed)
		case known:
			cached.ServeHTTP(writer, request)
		default:
			writer.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = writer.Write(page)
		}
	})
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

// reused answers with what next answered less than a time of fresh ago. Each request
// would otherwise run every check of the server again.
type reused struct {
	next http.Handler

	mu   sync.Mutex // Also held while next runs, so that it runs once for all who wait.
	at   time.Time
	last answer
}

func (r *reused) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	last := r.get(request)

	writer.Header().Set("Content-Type", last.header.Get("Content-Type"))
	writer.WriteHeader(last.status)
	_, _ = writer.Write(last.body)
}

func (r *reused) get(request *http.Request) answer {
	r.mu.Lock()
	defer r.mu.Unlock()

	if time.Since(r.at) >= fresh {
		var next answer

		next.header, next.status = http.Header{}, http.StatusOK
		// Others get this answer too, so one who leaves mustn't make the checks fail.
		r.next.ServeHTTP(&next, request.WithContext(context.WithoutCancel(request.Context())))
		r.at, r.last = time.Now(), next
	}

	return r.last
}

// answer keeps what a handler writes.
type answer struct {
	header http.Header
	status int
	body   []byte
}

func (a *answer) Header() http.Header { return a.header }

func (a *answer) Write(data []byte) (int, error) {
	a.body = append(a.body, data...)

	return len(data), nil
}

func (a *answer) WriteHeader(status int) { a.status = status }
