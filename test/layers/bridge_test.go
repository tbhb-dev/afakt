// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Rule go-observability-002: each program's logger is on the bridge to OpenTelemetry, and one package makes it.

package layers_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const bridge = "go.opentelemetry.io/contrib/bridges/otelslog"

// importsBridge reports whether name imports the otelslog bridge.
func importsBridge(repository fs.FS, name string) (bool, error) {
	text, err := fs.ReadFile(repository, name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), name, text, parser.ImportsOnly)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", name, err)
	}

	if file == nil {
		return false, nil
	}

	for _, imported := range file.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		if err == nil && (what == bridge || strings.HasPrefix(what, bridge+"/")) {
			return true, nil
		}
	}

	return false, nil
}

// bridged returns the files outside internal/platform/telemetry that import the bridge.
func bridged(repository fs.FS) ([]string, error) {
	names, err := goFiles(repository)
	if err != nil {
		return nil, err
	}

	var found []string

	for _, name := range names {
		if path.Dir(name) == "internal/platform/telemetry" {
			continue
		}

		uses, err := importsBridge(repository, name)
		if err != nil {
			return nil, err
		}

		if uses {
			found = append(found, name)
		}
	}

	return found, nil
}

func TestOnlyTelemetryImportsTheBridge(t *testing.T) {
	t.Parallel()

	found, err := bridged(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range found {
		t.Errorf("%s imports otelslog. Take the logger from internal/platform/telemetry", name)
	}

	planted := goFile("package q\nimport _ \"" + bridge + "\"\n")

	got, err := bridged(fstest.MapFS{
		"internal/platform/telemetry/x.go": planted,
		"internal/platform/health/x.go":    planted,
		"cmd/other-next/main.go":           planted,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"cmd/other-next/main.go", "internal/platform/health/x.go"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
