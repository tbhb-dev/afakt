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

func TestServe(t *testing.T) {
	t.Parallel()

	const (
		route = "/v1/llm/requests"
		kind  = "Content-Type"
		host  = "X-Forwarded-Host"
	)

	set := func(name string, values ...string) func(http.Header) {
		return func(header http.Header) { header[name] = values }
	}

	for name, test := range map[string]struct {
		change func(http.Header)
		status int
		answer string // How it starts.
	}{
		"good": {nil, http.StatusOK, "wl_1-A claude-code:primary hi"},
		"ignores old headers": {
			func(header http.Header) {
				header.Set("Afakt-Workload-Id", "other")
				header.Set("Afakt-Profile", "codex:other")
			},
			http.StatusOK,
			"wl_1-A claude-code:primary hi",
		},
		"no type":    {set(kind), http.StatusBadRequest, kind},
		"other type": {set(kind, "text/plain"), http.StatusBadRequest, kind},
		"two types":  {set(kind, "message/http", "message/http"), http.StatusBadRequest, kind},
		"no host":    {set(host), http.StatusBadRequest, host},
		"other host": {set(host, "example.com"), http.StatusBadRequest, host},
		"two hosts":  {set(host, "llm.afakt.internal", "a"), http.StatusBadRequest, host},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, route,
			strings.NewReader("hi"))
		request.Header = http.Header{
			kind: {"message/http"},
			host: {"llm.afakt.internal"},
		}

		if test.change != nil {
			test.change(request.Header)
		}

		answer := httptest.NewRecorder()
		llmlink.Serve(names{}, answer, request, "wl_1-A", "claude-code:primary")

		if answer.Code != test.status || !strings.HasPrefix(answer.Body.String(), test.answer) {
			t.Errorf("%s: %d %q", name, answer.Code, answer.Body)
		}
	}
}
