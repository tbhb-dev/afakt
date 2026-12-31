// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// request is what a client writes, and what has to happen.
type request struct {
	name, line, headers string
	status              int
	runs                bool // Whether the handler of the health route runs.
}

func requests() []request {
	const get = "GET " + route

	return []request{
		{"the route", get, right, http.StatusOK, true},
		{"with a query", get + "?x=1", right, http.StatusOK, true},
		{"another host", get, "Host: evil.example\r\nSec-Fetch-Site: same-origin\r\n", 403, false},
		{"another origin", get, right + "Origin: http://evil.example\r\n", 403, false},
		{"no Sec-Fetch-Site", get, "Host: " + host + "\r\n", 403, false},
		{"another site", get, "Host: " + host + "\r\nSec-Fetch-Site: same-site\r\n", 403, false},
		{"HEAD", "HEAD " + route, right, http.StatusMethodNotAllowed, false},
		{"POST", "POST " + route, right + "Content-Length: 0\r\n", 405, false},
		{"OPTIONS", "OPTIONS " + route, right, http.StatusMethodNotAllowed, false},
		{"OPTIONS * from another host", "OPTIONS *", "Host: evil.example\r\n", 403, false},
		{"two slashes first", "GET /" + route, right, http.StatusOK, false}, // The page.
		{"two slashes", "GET /api//v1/system/health", right, http.StatusNotFound, false},
		{"a dot", "GET /api/v1/./system/health", right, http.StatusNotFound, false},
		{"two dots", "GET /api/v1/x/../system/health", right, http.StatusNotFound, false},
		{"encoded dots", "GET /api/v1/x/%2e%2e/system/health", right, http.StatusNotFound, false},
		{"an encoded slash", "GET /api/v1/system%2Fhealth", right, http.StatusNotFound, false},
		{"an encoded first slash", "GET /api%2Fv1/system/health", right, 404, false},
		{"a trailing slash", get + "/", right, http.StatusNotFound, false},
		{"another route", "GET /api/v1/system/version", right, http.StatusNotFound, false},
		{"the old path", "GET /api/v1/health", right, http.StatusNotFound, false},
	}
}

// Through a real listener, the handler runs only for a GET of its exact path that passed
// every check.
func TestRequests(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32

	listeners := new(opened)
	built := started(t, deps(config(1), listeners.listen),
		func(writer http.ResponseWriter, _ *http.Request) {
			runs.Add(1)

			_, _ = writer.Write([]byte("ran"))
		})
	stop, ended := run(t, built)

	want := int32(0)

	for _, test := range requests() {
		got := exchange(t, listeners.listeners[0], test.line, test.headers)

		if test.runs {
			want++
		}

		if got.status != test.status || runs.Load() != want {
			t.Errorf("%s: %d %q, and %d runs, want %d and %d",
				test.name, got.status, got.body, runs.Load(), test.status, want)
		}

		check(t, test.name, test.line, got)
	}

	stop()

	err := result(t, ended)
	if err != nil {
		t.Error(err)
	}
}

// check looks at the headers of the answer to line, in the test called name.
func check(t *testing.T, name, line string, got answer) {
	t.Helper()

	path, err := url.PathUnescape(strings.Fields(line)[1])
	if err != nil {
		t.Fatal(err)
	}

	cache := "no-cache"
	if strings.HasPrefix(path, "/api/") {
		cache = "no-store"
	}

	for header, want := range map[string]string{
		"Cache-Control": cache, "X-Content-Type-Options": "nosniff",
		"Cross-Origin-Resource-Policy": "same-origin", "Access-Control-Allow-Origin": "",
	} {
		if value := got.header.Get(header); value != want {
			t.Errorf("%s: %s is %q, want %q", name, header, value, want)
		}
	}

	if got.status == http.StatusMethodNotAllowed && got.header.Get("Allow") != http.MethodGet {
		t.Errorf("%s: Allow %q", name, got.header.Get("Allow"))
	}
}
