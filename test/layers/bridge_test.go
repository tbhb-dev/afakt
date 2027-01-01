// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Rule go-observability-002: each program's logger is on the bridge to OpenTelemetry, and one package makes it.

package layers_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"
)

// bridged returns the files outside internal/platform/telemetry that import the bridge.
func bridged(t *testing.T, repository fs.FS) []string {
	t.Helper()

	names, err := goFiles(repository)
	if err != nil {
		t.Fatal(err)
	}

	var found []string

	for _, name := range names {
		text, err := fs.ReadFile(repository, name)
		if err != nil {
			t.Fatal(err)
		}

		file, err := parser.ParseFile(token.NewFileSet(), name, text, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imported := range file.Imports {
			if imported.Path.Value == strconv.Quote("go.opentelemetry.io/contrib/bridges/otelslog") &&
				path.Dir(name) != "internal/platform/telemetry" {
				found = append(found, name)
			}
		}
	}

	return found
}

func TestOnlyTelemetryImportsTheBridge(t *testing.T) {
	t.Parallel()

	for _, name := range bridged(t, os.DirFS("../..")) {
		t.Errorf("%s imports otelslog. Take the logger from internal/platform/telemetry", name)
	}

	planted := goFile("package q\nimport _ \"go.opentelemetry.io/contrib/bridges/otelslog\"\n")
	got := bridged(t, fstest.MapFS{
		"internal/platform/telemetry/x.go": planted, "internal/platform/health/x.go": planted,
		"cmd/p-next/main.go": planted,
	})

	if want := []string{"cmd/p-next/main.go", "internal/platform/health/x.go"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
