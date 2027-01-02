// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiwire_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// Safety: a code that a caller sends reads back as it was sent.
func TestCodeKeepsReason(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		sent := rapid.StringMatching(`[A-Z][A-Za-z]{0,62}`).Draw(run, "code")

		if got := apiwire.Code(apiwire.Reason(sent)); got != sent {
			run.Fatalf("%s reads back as %s", sent, got)
		}
	})

	if got := apiwire.Code("image-in-another-cache"); got != "ImageInAnotherCache" {
		t.Errorf("got %s", got)
	}
}

// Safety: a server with a schema that it can't read doesn't start, so no route
// goes unchecked.
func TestGuardNeedsEverySchema(t *testing.T) {
	t.Parallel()

	file := func(text string) *fstest.MapFile {
		made := new(fstest.MapFile)
		made.Data = []byte(text)

		return made
	}
	files := fstest.MapFS{
		"broken.yaml":   file("type: ["),
		"dangling.yaml": file("properties: {a: {$ref: ./missing.yaml}}"),
	}

	for _, name := range []string{"absent.yaml", "broken.yaml", "dangling.yaml"} {
		_, err := apiwire.Guard(files, map[string]apiwire.Route{
			"POST /v1/x": {Schema: name, Limit: 0, Refusal: nil},
		}, problemdetails.Errors{Log: slog.New(slog.DiscardHandler)})
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestGuardLoadsLogSchemas(t *testing.T) {
	t.Parallel()

	_, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		"POST /output": {Schema: "common/v1/schemas/LogOutput.yaml", Limit: 0, Refusal: nil},
		"POST /gap":    {Schema: "common/v1/schemas/LogGap.yaml", Limit: 0, Refusal: nil},
		"POST /end":    {Schema: "common/v1/schemas/LogEnd.yaml", Limit: 0, Refusal: nil},
		"POST /state":  {Schema: "common/v1/schemas/LogState.yaml", Limit: 0, Refusal: nil},
	}, problemdetails.Errors{Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: a body over the limit of its route never gets to the decoder.
func TestGuardLimit(t *testing.T) {
	t.Parallel()

	const limit = 8

	made := new(fstest.MapFile)
	made.Data = []byte("type: object")

	guard, err := apiwire.Guard(fstest.MapFS{"any.yaml": made}, map[string]apiwire.Route{
		"POST /v1/x": {Schema: "any.yaml", Limit: limit, Refusal: nil},
	}, problemdetails.Errors{Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /v1/x", guard(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNoContent)
		},
	)))

	for body, want := range map[string]int{
		`{"a":12}`:  http.StatusNoContent,
		`{"a":123}`: http.StatusBadRequest,
		"":          http.StatusNoContent,
	} {
		answer := httptest.NewRecorder()
		mux.ServeHTTP(answer, httptest.NewRequestWithContext(
			t.Context(), http.MethodPost, "/v1/x", strings.NewReader(body),
		))

		if answer.Code != want {
			t.Errorf("%q: status %d", body, answer.Code)
		}
	}
}
