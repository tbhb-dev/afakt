// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
)

// names answers with the names and the message that arrived.
type names struct{}

func (names) Serve(
	_ context.Context, writer http.ResponseWriter, message io.Reader, workloadID, profile string,
) {
	_, _ = io.WriteString(writer, workloadID+" "+profile+" ")
	_, _ = io.Copy(writer, message)
}

func TestHandle(t *testing.T) {
	t.Parallel()

	const (
		route    = "/v1/llm/requests"
		kind     = "Content-Type"
		host     = "X-Forwarded-Host"
		workload = "Afakt-Workload-Id"
		profile  = "Afakt-Profile"
	)

	mux := http.NewServeMux()
	llmlink.Handle(mux, names{})

	set := func(name string, values ...string) func(http.Header) {
		return func(header http.Header) { header[name] = values }
	}

	for name, test := range map[string]struct {
		path   string
		change func(http.Header)
		status int
		answer string // How it starts.
	}{
		"good":             {route, nil, 200, "wl_1-A not checked/here hi"},
		"longest ID":       {route, set(workload, strings.Repeat("a", 64)), 200, "aaa"},
		"no type":          {route, set(kind), 400, kind},
		"other type":       {route, set(kind, "text/plain"), 400, kind},
		"two types":        {route, set(kind, "message/http", "message/http"), 400, kind},
		"no host":          {route, set(host), 400, host},
		"other host":       {route, set(host, "example.com"), 400, host},
		"two hosts":        {route, set(host, "llm.afakt.internal", "a"), 400, host},
		"no workload":      {route, set(workload), 400, workload},
		"empty workload":   {route, set(workload, ""), 400, workload},
		"long workload":    {route, set(workload, strings.Repeat("a", 65)), 400, workload},
		"strange workload": {route, set(workload, "a/b"), 400, workload},
		"two workloads":    {route, set(workload, "a", "a"), 400, workload},
		"no profile":       {route, set(profile), 400, profile},
		"two profiles":     {route, set(profile, "a", "a"), 400, profile},
		"other path":       {"/healthz", nil, 404, ""},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, test.path,
			strings.NewReader("hi"))
		request.Header = http.Header{
			kind:     {"message/http"},
			host:     {"llm.afakt.internal"},
			workload: {"wl_1-A"},
			profile:  {"not checked/here"},
		}

		if test.change != nil {
			test.change(request.Header)
		}

		answer := httptest.NewRecorder()
		mux.ServeHTTP(answer, request)

		if answer.Code != test.status || !strings.HasPrefix(answer.Body.String(), test.answer) {
			t.Errorf("%s: %d %q", name, answer.Code, answer.Body)
		}
	}
}
