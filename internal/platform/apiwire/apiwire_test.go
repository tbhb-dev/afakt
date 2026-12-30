// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiwire_test

import (
	"log/slog"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/apiwire"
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
			"POST /v1/x": {Schema: name, Refusal: nil},
		}, problemdetails.Errors{Log: slog.New(slog.DiscardHandler)})
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
