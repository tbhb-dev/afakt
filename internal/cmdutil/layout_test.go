// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCommandLayout(t *testing.T) {
	t.Parallel()

	files := commandFiles(t)
	if len(files) == 0 {
		t.Fatal("missing internal/cmd sources")
	}

	for name, filename := range files {
		checkSource(t, name, filename)
	}
}

func commandFiles(t *testing.T) map[string]string {
	t.Helper()

	files := make(map[string]string)

	// Windows runfiles can have a manifest without a symlink tree.
	if manifest := os.Getenv("RUNFILES_MANIFEST_FILE"); manifest != "" {
		data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
		if err != nil {
			t.Fatal(err)
		}

		prefix := os.Getenv("TEST_WORKSPACE") + "/internal/cmd/"

		for line := range strings.Lines(string(data)) {
			name, filename, _ := strings.Cut(strings.TrimSpace(line), " ")
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".go") {
				files[name] = filename
			}
		}

		return files
	}

	err := filepath.WalkDir("../cmd", func(filename string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(filename, ".go") {
			files[filepath.ToSlash(filename)] = filename
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func checkSource(t *testing.T, name, filename string) {
	t.Helper()

	positions := token.NewFileSet()

	file, err := parser.ParseFile(positions, filename, nil, parser.SkipObjectResolution)
	if err != nil || file == nil {
		t.Fatal(err)

		return
	}

	want := strings.ReplaceAll(path.Base(path.Dir(name)), "-", "")
	got := file.Name.Name

	// External tests use Go's _test suffix and can capture process output.
	test := strings.HasSuffix(name, "_test.go")
	if test {
		got = strings.TrimSuffix(got, "_test")
	}

	if got != want {
		t.Errorf("%s: package %s, want %s", name, got, want)
	}

	if !test {
		checkStreams(t, positions, file)
	}
}

// Apply go-cli-008 throughout the tree, including namespace commands that
// double as leaves. A writer passed to fmt.Fprint may come from the factory,
// but process streams and default loggers bypass that injection.
var processOutput = regexp.MustCompile(
	"^(print(ln)?$|fmt[.]Print|os[.](Exit|Stdout|Stderr|NewFile)$|" +
		"log[.](Fatal|Print|Panic|Default|Output|Writer)|" +
		"log/slog[.](Debug|Info|Warn|Error|Log|LogAttrs|Default)(Context)?$)",
)

func checkStreams(t *testing.T, positions *token.FileSet, file *ast.File) {
	t.Helper()

	imports := make(map[string]string)

	for _, spec := range file.Imports {
		pkg, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}

		local := path.Base(pkg)
		if spec.Name != nil {
			local = spec.Name.Name
		}

		if local == "." {
			t.Errorf("%s: dot import obscures output calls", positions.Position(spec.Pos()))
		}

		imports[local] = pkg
	}

	for node := range ast.Preorder(file) {
		symbol := outputSymbol(node, imports)
		if processOutput.MatchString(symbol) {
			pos := positions.Position(node.Pos())
			t.Errorf("%s: forbidden %s, return errors and use factory streams", pos, symbol)
		}
	}
}

func outputSymbol(node ast.Node, imports map[string]string) string {
	switch expr := node.(type) {
	case *ast.CallExpr:
		if id, ok := expr.Fun.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.SelectorExpr:
		if id, ok := expr.X.(*ast.Ident); ok {
			return imports[id.Name] + "." + expr.Sel.Name
		}
	}

	return ""
}
