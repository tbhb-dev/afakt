// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/otlp"
)

func TestTraces(t *testing.T) {
	t.Parallel()

	const body = `{"resourceSpans":[{"scopeSpans":[{"spans":[{
		"traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","name":"hello"
	}]}]}]}`

	var logs strings.Builder

	log := slog.New(slog.NewJSONHandler(&logs, nil))
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/v1/traces",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	resp := httptest.NewRecorder()
	otlp.Traces(log).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK || resp.Body.String() != "{}" {
		t.Fatalf("export: %d %s", resp.Code, resp.Body)
	}

	if !strings.Contains(logs.String(), `"span":"hello"`) {
		t.Fatalf("missing span in %s", logs.String())
	}
}
