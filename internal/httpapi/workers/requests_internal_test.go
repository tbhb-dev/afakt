// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const patchPattern = "PATCH /api/v1/workers/{ref}"

// patched is a change of labels with a worker's tag.
func patched(ctx context.Context, raw string) *http.Request {
	request := httptest.NewRequestWithContext(ctx, http.MethodPatch, "/api/v1/workers/studio",
		strings.NewReader(raw))
	request.Header.Set(tagField, `"worker_01kc000000e008000000000001:1"`)
	request.Pattern = patchPattern

	return request
}

// The check takes nothing that the schema refuses, and no change to a label of the
// worker.
func FuzzLabelPatch(f *testing.F) {
	for _, seed := range []string{
		`[{"op":"add","path":"/labels/room","value":"study"}]`,
		`[{"op":"replace","path":"/labels/a.b_c-1","value":""}]`,
		`[{"op":"remove","path":"/labels/room"}]`,
		`[{"op":"remove","path":"/labels/room","value":null}]`,
		`[{"op":"add","path":"/labels/os","value":"plan9"}]`,
		`[{"op":"add","path":"/labels/a~1b","value":"x"}]`,
		`[{"Op":"add","path":"/labels/a","value":"x"}]`,
		`[{"op":"add","op":"remove","path":"/labels/a"}]`,
		`[null]`, `{}`, ``,
	} {
		f.Add(seed)
	}

	problems := problemdetails.Errors{Log: slog.New(slog.DiscardHandler)}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		patchPattern: {
			Schema: "workers/v1/schemas/UpdateWorkerRequest.yaml", Limit: 0, Refusal: nil,
		},
	}, problems)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		err := checkPatch(httptest.NewRecorder(), patched(t.Context(), raw))
		if err != nil {
			return
		}

		taken := false
		recorder := httptest.NewRecorder()
		guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { taken = true })).
			ServeHTTP(recorder, patched(t.Context(), raw))

		if !taken || raw == "" {
			t.Errorf("%q: taken against the schema: %s", raw, recorder.Body)
		}

		for _, own := range []string{`/labels/os"`, `/labels/architecture"`, `/labels/hypervisor"`} {
			if strings.Contains(raw, own) {
				t.Errorf("%q: took a label of the worker", raw)
			}
		}
	})
}
