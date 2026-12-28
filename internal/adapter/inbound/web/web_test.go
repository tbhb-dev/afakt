// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/web"
)

const (
	origin = "http://afakt.localhost:8082"
	host   = "afakt.localhost:8082"
	health = "/api/v1/health"
	same   = "same-origin"
	fetch  = "Sec-Fetch-Site"
)

// ask sends one request. An empty value of headers leaves the header out.
func ask(
	ctx context.Context, handler http.Handler, method, path, host string, headers http.Header,
) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(ctx, method, "/", nil)
	request.URL.Path, request.Host, request.Header = path, host, headers
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, request)

	return answer
}

// counted is a health route that counts its runs.
func counted(runs *atomic.Int32) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		number := runs.Add(1)

		writer.Header().Set("Content-Type", "application/json")

		if request.Context().Err() != nil {
			writer.WriteHeader(http.StatusInternalServerError)
		}

		_, _ = fmt.Fprint(writer, number)
	})
}

func TestChecks(t *testing.T) {
	t.Parallel()

	own := func(site ...string) http.Header { return http.Header{fetch: site} }
	from := func(values ...string) http.Header {
		return http.Header{fetch: {same}, "Origin": values}
	}

	for name, test := range map[string]struct {
		path, host string
		headers    http.Header
		status     int
	}{
		"the page":               {"/", host, nil, 200},
		"health":                 {health, host, own(same), 200},
		"health with own Origin": {health, host, from(origin), 200},
		"a link on another site": {"/runs", host, own("cross-site"), 200},

		"page, no Host":     {"/", "", nil, 403},
		"page, wrong Host":  {"/", "evil.example:8082", nil, 403},
		"health, no Host":   {health, "", own(same), 403},
		"health, rebinding": {health, "evil.example:8082", own(same), 403},
		"loopback address":  {health, "127.0.0.1:8082", own(same), 403},
		"localhost":         {health, "localhost:8082", own(same), 403},
		"no port":           {health, "afakt.localhost", own(same), 403},

		"page, wrong Origin":   {"/", host, from("http://evil.example"), 403},
		"health, wrong Origin": {health, host, from("http://evil.example"), 403},
		"Origin null":          {health, host, from("null"), 403},
		"Origin other port":    {health, host, from("http://afakt.localhost:3000"), 403},
		"Origin other scheme":  {health, host, from("https://" + host), 403},
		"Origin empty":         {health, host, from(""), 403},
		"two Origins":          {health, host, from(origin, "http://evil.example"), 403},

		"no Sec-Fetch-Site": {health, host, nil, 403},
		"same-site":         {health, host, own("same-site"), 403},
		"cross-site":        {health, host, own("cross-site"), 403},
		"typed address":     {health, host, own("none"), 403},
		"two values":        {health, host, own(same, "same-site"), 403},
		"closed route":      {"/api/v1/secrets", host, own(same), 404},
		"the app's files":   {"/assets/app.js", host, nil, 404},
	} {
		var runs atomic.Int32

		answer := ask(t.Context(), web.New(origin, counted(&runs)), "GET", test.path, test.host,
			test.headers)
		if answer.Code != test.status || test.status != 200 && runs.Load() != 0 {
			t.Errorf("%s: %d after %d runs, want %d", name, answer.Code, runs.Load(), test.status)
		}
	}
}

// sent is what a request of TestAnyRequest holds.
type sent struct {
	method, path, host string
	origins, sites     []string
}

// drawRequest draws mostly right values, so that many requests reach the routes.
func drawRequest(draw *rapid.T) sent {
	values := func(name, good string) []string {
		one := rapid.SampledFrom([]string{good, "", "same-site", "http://evil.example"})

		return rapid.OneOf(rapid.Just([]string{good}), rapid.SliceOfN(one, 0, 2)).Draw(draw, name)
	}

	hosts := []string{host, host, host, "", "evil.example"}

	return sent{
		method: rapid.SampledFrom([]string{"GET", "HEAD", "POST", "DELETE", "OPTIONS"}).
			Draw(draw, "method"),
		path: rapid.OneOf(
			rapid.SampledFrom([]string{health, health + "/", "/api/v1/secrets", "/assets/a.js"}),
			rapid.StringMatching(`/(api|assets|x)?(/[a-z0-9.]{0,6}){0,3}`),
		).Draw(draw, "path"),
		host:    rapid.SampledFrom(hosts).Draw(draw, "host"),
		origins: values("origin", origin),
		sites:   values("site", same),
	}
}

// passes says whether a request passes the checks.
func (s sent) passes() bool {
	return s.host == host &&
		(!strings.HasPrefix(s.path, "/api/") || slices.Equal(s.sites, []string{same})) &&
		!slices.ContainsFunc(s.origins, func(value string) bool { return value != origin })
}

// model says which status a request gets, and whether it runs the health route. It's the
// table of routes and checks.
func (s sent) model() (int, int32) {
	below := strings.HasPrefix(s.path, "/api/")

	switch {
	case !s.passes():
		return http.StatusForbidden, 0
	case s.path != health && (below || strings.HasPrefix(s.path, "/assets/")):
		return http.StatusNotFound, 0
	case s.method != "GET":
		return http.StatusMethodNotAllowed, 0
	case s.path == health:
		return http.StatusOK, 1
	default:
		return http.StatusOK, 0
	}
}

// Whatever a request holds, it gets the answer of the model, with the headers.
func TestAnyRequest(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		request := drawRequest(draw)
		headers := http.Header{}

		if len(request.origins) > 0 {
			headers["Origin"] = request.origins
		}

		if len(request.sites) > 0 {
			headers[fetch] = request.sites
		}

		var runs atomic.Int32

		answer := ask(draw.Context(), web.New(origin, counted(&runs)), request.method,
			request.path, request.host, headers)

		want, wantRuns := request.model()
		if answer.Code != want || runs.Load() != wantRuns {
			draw.Fatalf("%d after %d runs, want %d after %d",
				answer.Code, runs.Load(), want, wantRuns)
		}

		checkHeaders(draw, answer.Header(), strings.HasPrefix(request.path, "/api/"))
	})
}

func checkHeaders(draw *rapid.T, got http.Header, api bool) {
	cache := map[bool]string{true: "no-store", false: "no-cache"}[api]

	for name, want := range map[string]string{
		"Content-Security-Policy": "default-src 'self'; object-src 'none'; base-uri 'none'; " +
			"frame-ancestors 'none'; form-action 'self'",
		"Cross-Origin-Opener-Policy":   same,
		"Cross-Origin-Resource-Policy": same,
		"Referrer-Policy":              "no-referrer",
		"X-Content-Type-Options":       "nosniff",
		"Cache-Control":                cache,
		"Access-Control-Allow-Origin":  "",
	} {
		if got.Get(name) != want {
			draw.Fatalf("%s: %q, want %q", name, got.Get(name), want)
		}
	}
}

// The page needs no exception in the content security policy.
func TestPage(t *testing.T) {
	t.Parallel()

	answer := ask(t.Context(), web.New(origin, nil), "GET", "/", host, nil)
	body := answer.Body.String()

	if answer.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.Contains(body, "no web UI yet") {
		t.Error("not the page:", body)
	}

	for _, refused := range []string{"<script", "<style", "style="} {
		if strings.Contains(body, refused) {
			t.Error("the page has", refused)
		}
	}
}

// The checks of the server run once a second at most, and again after a second.
func TestHealthReused(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		handler := web.New(origin, counted(&runs))
		get := func(ctx context.Context, want string) {
			request := httptest.NewRequestWithContext(ctx, "GET", health, nil)
			request.Host = host
			request.Header.Set(fetch, same)

			answer := httptest.NewRecorder()
			handler.ServeHTTP(answer, request)

			if answer.Code != 200 || answer.Body.String() != want ||
				answer.Header().Get("Content-Type") != "application/json" {
				t.Errorf("%d %q, want %q", answer.Code, answer.Body, want)
			}
		}

		// The one who asks first has left, and that doesn't fail the checks for others.
		left, leave := context.WithCancel(t.Context())
		leave()
		get(left, "1")
		time.Sleep(time.Second - time.Nanosecond)
		get(t.Context(), "1")
		time.Sleep(time.Nanosecond)
		get(t.Context(), "2")
	})
}

// Requests that come while the checks run wait for their answer.
func TestHealthOnceForAll(t *testing.T) {
	t.Parallel()

	var (
		runs    atomic.Int32
		waiting sync.WaitGroup
	)

	handler := web.New(origin, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		runs.Add(1)
		time.Sleep(100 * time.Millisecond)
	}))

	for range 10 {
		waiting.Go(func() {
			ask(t.Context(), handler, "GET", health, host, http.Header{fetch: {same}})
		})
	}

	waiting.Wait()

	if runs.Load() != 1 {
		t.Error("the checks ran", runs.Load(), "times")
	}
}
