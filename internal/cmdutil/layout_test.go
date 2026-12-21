// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil_test

import (
	"go/ast"
	"go/constant"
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

	positions := token.NewFileSet()
	files := make(map[string]*ast.File)

	for name, filename := range internalFiles(t) {
		files[name] = parseLayout(t, positions, filename, nil)
	}

	helpers := bannedHelpers(t, files)
	commands := 0

	for name, file := range files {
		if !strings.HasPrefix(name, "cmd/") {
			continue
		}

		commands++

		checkPackage(t, name, file)

		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		for _, problem := range violations(file, importsOf(t, file), helpers) {
			t.Errorf("%s: forbidden %s, return errors and use factory streams",
				positions.Position(problem.pos), problem.symbol)
		}
	}

	if commands == 0 {
		t.Fatal("missing internal/cmd sources")
	}
}

func internalFiles(t *testing.T) map[string]string {
	t.Helper()

	files := make(map[string]string)

	// Windows runfiles can have a manifest without a symlink tree.
	if manifest := os.Getenv("RUNFILES_MANIFEST_FILE"); manifest != "" {
		data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
		if err != nil {
			t.Fatal(err)
		}

		prefix := os.Getenv("TEST_WORKSPACE") + "/internal/"

		for line := range strings.Lines(string(data)) {
			name, filename, _ := strings.Cut(strings.TrimSpace(line), " ")
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".go") {
				files[strings.TrimPrefix(name, prefix)] = filename
			}
		}

		return files
	}

	err := filepath.WalkDir("..", func(filename string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(filename, ".go") {
			files[strings.TrimPrefix(filepath.ToSlash(filename), "../")] = filename
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func checkPackage(t *testing.T, name string, file *ast.File) {
	t.Helper()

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
}

// Apply go-cli-008 throughout the tree, including namespace commands that
// double as leaves. A writer passed to fmt.Fprint may come from the factory,
// but process streams and default loggers bypass that injection.
var processOutput = regexp.MustCompile(
	"^(print(ln)?$|fmt[.]Print|os[.](Exit|Stdout|Stderr|NewFile)$|" +
		`(syscall|golang[.]org/x/sys/(unix|windows|plan9))[.]Exit(Process)?$|` +
		"log[.](Fatal|Print|Panic|Default|Output|Writer)|" +
		"log/slog[.](Debug|Info|Warn|Error|Log|LogAttrs|Default)(Context)?$)",
)

const syscallWrite = "syscall.Write"

const internalPath = "go.tbhb.dev/afakt/internal/"

type violation struct {
	pos    token.Pos
	symbol string
}

// Limit the scan to one helper call. Index direct violations in package
// functions without following calls from those functions to other helpers.
func bannedHelpers(t *testing.T, files map[string]*ast.File) map[string]string {
	t.Helper()

	helpers := make(map[string]string)

	for name, file := range files {
		dir := path.Dir(name)
		if !helperSource(name, dir) {
			continue
		}

		imports := importsOf(t, file)

		for _, decl := range file.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Body == nil {
				continue
			}

			if problems := violations(function.Body, imports, nil); len(problems) > 0 {
				helpers[internalPath+dir+"."+function.Name.Name] = problems[0].symbol
			}
		}
	}

	return helpers
}

func helperSource(name, dir string) bool {
	return !strings.HasPrefix(name, "cmd/") && !strings.HasSuffix(name, "_test.go") &&
		dir != "cmdutil" && dir != "support/output"
}

func importsOf(t *testing.T, file *ast.File) map[string]string {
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

		imports[local] = pkg
	}

	return imports
}

func violations(root ast.Node, imports, helpers map[string]string) []violation {
	var problems []violation

	ast.PreorderStack(root, nil, func(node ast.Node, parents []ast.Node) bool {
		symbol := outputSymbol(node, imports)

		switch {
		case helpers[symbol] != "":
			symbol += " calls " + helpers[symbol]
		case symbol == "dot import", processOutput.MatchString(symbol),
			rawWrite(symbol, node, parents):
		default:
			return true
		}

		problems = append(problems, violation{node.Pos(), symbol})

		return true
	})

	return problems
}

// A saved function value can bypass the descriptor check. Reject references
// unless we can inspect the first argument of a direct call.
func rawWrite(symbol string, node ast.Node, parents []ast.Node) bool {
	switch symbol {
	case syscallWrite, "syscall.WriteFile",
		"golang.org/x/sys/unix.Write", "golang.org/x/sys/windows.WriteFile":
	default:
		return false
	}

	call, ok := parents[len(parents)-1].(*ast.CallExpr)
	if !ok || call.Fun != node || len(call.Args) == 0 {
		return true
	}

	return processFD(ast.Unparen(call.Args[0]))
}

func processFD(descriptor ast.Expr) bool {
	// The selector scan already rejects os.Stdout and os.Stderr inside
	// Fd calls, including conversions to int or windows.Handle.
	conversion, isCall := descriptor.(*ast.CallExpr)
	if isCall && len(conversion.Args) == 1 && isFDType(conversion.Fun) {
		descriptor = ast.Unparen(conversion.Args[0])
	}

	literal, ok := descriptor.(*ast.BasicLit)
	if !ok || literal.Kind != token.INT {
		return false
	}

	value, exact := constant.Int64Val(constant.MakeFromLiteral(literal.Value, token.INT, 0))

	return exact && (value == 1 || value == 2)
}

func isFDType(expr ast.Expr) bool {
	switch name := expr.(type) {
	case *ast.Ident:
		return name.Name == "int" || name.Name == "uintptr"
	case *ast.SelectorExpr:
		return name.Sel.Name == "Handle"
	}

	return false
}

func outputSymbol(node ast.Node, imports map[string]string) string {
	switch expr := node.(type) {
	case *ast.ImportSpec:
		if expr.Name != nil && expr.Name.Name == "." {
			return "dot import"
		}
	case *ast.CallExpr:
		if id, ok := expr.Fun.(*ast.Ident); ok {
			if pkg := imports["."]; pkg != "" && ast.IsExported(id.Name) {
				return pkg + "." + id.Name
			}

			return id.Name
		}
	case *ast.SelectorExpr:
		if id, ok := expr.X.(*ast.Ident); ok {
			return imports[id.Name] + "." + expr.Sel.Name
		}
	}

	return ""
}

func parseLayout(t *testing.T, positions *token.FileSet, filename string, source any) *ast.File {
	t.Helper()

	file, err := parser.ParseFile(positions, filename, source, parser.SkipObjectResolution)
	if err != nil || file == nil {
		t.Fatal(err)

		return new(ast.File)
	}

	return file
}

func TestStreamViolations(t *testing.T) {
	t.Parallel()

	helper := parseLayout(t, token.NewFileSet(), "helper.go", `package helper
		import f "fmt"
		func Print() { f.Println("oops") }
		func Indirect() { Print() }
		func Safe() {}
	`)
	helpers := bannedHelpers(t, map[string]*ast.File{
		"helper/helper.go":         helper,
		"cmdutil/helper.go":        helper,
		"support/output/helper.go": helper,
	})

	const header = `package leaf
		import (
			s "syscall"
			"golang.org/x/sys/unix"
			w "golang.org/x/sys/windows"
			o "os"
			h "go.tbhb.dev/afakt/internal/helper"
			"go.tbhb.dev/afakt/internal/cmdutil"
			"go.tbhb.dev/afakt/internal/support/output"
		)
		func run() { `

	for _, testCase := range []struct{ body, want string }{
		{"s.Exit(1)", "syscall.Exit"},
		{"exit := unix.Exit; exit(2)", "golang.org/x/sys/unix.Exit"},
		{"w.Exit(1)", "golang.org/x/sys/windows.Exit"},
		{"s.Write(1, nil)", syscallWrite},
		{"unix.Write(2, nil)", "golang.org/x/sys/unix.Write"},
		{"w.WriteFile(w.Handle(1), []byte{}, new(uint32), nil)", "golang.org/x/sys/windows.WriteFile"},
		{"write := s.Write; write(2, nil)", syscallWrite},
		{"s.Write(int(o.Stdout.Fd()), nil)", "os.Stdout"},
		{"unix.Write(int(o.Stderr.Fd()), nil)", "os.Stderr"},
		{"h.Print()", internalPath + "helper.Print calls fmt.Println"},
		{"s.Write(3, nil)", ""},
		{"h.Indirect(); h.Safe(); cmdutil.Print(); output.Print()", ""},
	} {
		file := parseLayout(t, token.NewFileSet(), "leaf.go", header+testCase.body+" }")
		got := violations(file, importsOf(t, file), helpers)

		if testCase.want == "" && len(got) == 0 {
			continue
		}

		if len(got) != 1 || got[0].symbol != testCase.want {
			t.Errorf("%s: got %v, want %q", testCase.body, got, testCase.want)
		}
	}
}
