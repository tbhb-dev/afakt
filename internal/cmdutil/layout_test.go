// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil_test

import (
	"go/ast"
	"go/build/constraint"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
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

	for _, problem := range layoutViolations(t, positions, files) {
		t.Errorf("%s: forbidden %s, return errors and use factory streams",
			positions.Position(problem.pos), problem.symbol)
	}
}

func layoutViolations(
	t *testing.T,
	positions *token.FileSet,
	files map[string]*ast.File,
) []violation {
	t.Helper()

	var problems []violation

	helpers := bannedHelpers(t, positions, files)
	commands := 0

	for name, file := range files {
		if strings.HasPrefix(name, "cmd/") {
			commands++

			checkPackage(t, name, file)
		} else if !streamPackage(name) {
			continue
		}

		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		problems = append(problems, violations(file, sourceOf(t, name, file), helpers)...)
	}

	if commands == 0 {
		t.Fatal("missing internal/cmd sources")
	}

	return problems
}

// Scan internal/cmd and its internal helpers. The suites in test/e2e run
// the linked binaries and are outside the command tree.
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
		`(syscall|golang[.]org/x/sys/(unix|windows))[.]Std(out|err)$|` +
		`(syscall|golang[.]org/x/sys/windows)[.]GetStdHandle$|` +
		"log[.](Fatal|Print|Panic|Default|Output|Writer)|" +
		"log/slog[.](Debug|Info|Warn|Error|Log|LogAttrs|Default)(Context)?$)",
)

const (
	syscallWrite = "syscall.Write"
	unixWrite    = "golang.org/x/sys/unix.Write"
)

const internalPath = "go.tbhb.dev/afakt/internal/"

type violation struct {
	pos    token.Pos
	symbol string
}

func streamPackage(name string) bool {
	dir := path.Dir(name)

	return dir == "cmdutil" || dir == "support/output"
}

// Resolve concrete method selections against internal sources only. Bazel
// supplies files for multiple platforms and no external export data, so
// keep partial type information even when some names cannot be resolved.
type module struct {
	positions *token.FileSet
	files     map[string][]*ast.File
	packages  map[string]*types.Package
	info      types.Info
}

func (m *module) Import(pkg string) (*types.Package, error) {
	if cached := m.packages[pkg]; cached != nil {
		return cached, nil
	}

	stub := types.NewPackage(pkg, path.Base(pkg))
	m.packages[pkg] = stub

	if len(m.files[pkg]) == 0 {
		stub.MarkComplete()

		return stub, nil
	}

	var config types.Config

	config.Importer = m
	config.IgnoreFuncBodies = !strings.HasPrefix(pkg, internalPath+"cmd/")
	config.Error = func(error) {}

	checked, _ := config.Check(pkg, m.positions, m.files[pkg], &m.info)
	m.packages[pkg] = checked

	return checked, nil
}

type helperIndex struct {
	uses   map[*ast.Ident]types.Object
	banned map[token.Pos]string
}

// Follow exactly one helper from a command. Index only direct violations,
// without tracing calls between helpers or dispatch through interfaces.
// For package variables, inspect declaration expressions only. This misses
// assignments in init and streams returned by function calls.
func bannedHelpers(
	t *testing.T,
	positions *token.FileSet,
	files map[string]*ast.File,
) *helperIndex {
	t.Helper()

	var resolver module

	resolver.positions = positions
	resolver.files = make(map[string][]*ast.File)
	resolver.packages = make(map[string]*types.Package)
	resolver.info.Uses = make(map[*ast.Ident]types.Object)

	helpers := helperIndex{resolver.info.Uses, make(map[token.Pos]string)}

	for name, file := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		pkg := internalPath + path.Dir(name)
		resolver.files[pkg] = append(resolver.files[pkg], file)

		if !strings.HasPrefix(name, "cmd/") && !streamPackage(name) {
			helpers.index(file, sourceOf(t, name, file))
		}
	}

	for pkg := range resolver.files {
		if strings.HasPrefix(pkg, internalPath+"cmd/") {
			_, _ = resolver.Import(pkg)
		}
	}

	return &helpers
}

func (h *helperIndex) index(file *ast.File, src source) {
	for _, decl := range file.Decls {
		switch item := decl.(type) {
		case *ast.FuncDecl:
			if item.Body != nil {
				h.record(item.Name, item.Body, src)
			}
		case *ast.GenDecl:
			if item.Tok == token.VAR {
				h.bindings(item, src)
			}
		}
	}
}

func (h *helperIndex) bindings(decl *ast.GenDecl, src source) {
	for _, spec := range decl.Specs {
		binding, ok := spec.(*ast.ValueSpec)
		if !ok || len(binding.Names) != len(binding.Values) {
			continue
		}

		for i, value := range binding.Values {
			h.record(binding.Names[i], value, src)
		}
	}
}

func (h *helperIndex) record(name *ast.Ident, body ast.Node, src source) {
	if problems := violations(body, src, nil); len(problems) > 0 {
		h.banned[name.Pos()] = internalPath + src.dir + "." + name.Name + " calls " + problems[0].symbol
	}
}

type source struct {
	dir     string
	imports map[string]string
	windows bool
}

func sourceOf(t *testing.T, name string, file *ast.File) source {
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

	return source{path.Dir(name), imports, windowsOnly(path.Base(name), file)}
}

var windowsFilename = regexp.MustCompile(`_windows(_(386|amd64|arm|arm64))?[.]go$`)

func windowsOnly(name string, file *ast.File) bool {
	if windowsFilename.MatchString(name) {
		return true
	}

	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			break
		}

		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) {
				expr, err := constraint.Parse(comment.Text)

				return err == nil && expr != nil && requiresWindows(expr)
			}
		}
	}

	return false
}

func requiresWindows(expr constraint.Expr) bool {
	switch term := expr.(type) {
	case *constraint.TagExpr:
		return term.Tag == "windows"
	case *constraint.AndExpr:
		return requiresWindows(term.X) || requiresWindows(term.Y)
	case *constraint.OrExpr:
		return requiresWindows(term.X) && requiresWindows(term.Y)
	default:
		return false
	}
}

func violations(root ast.Node, src source, helpers *helperIndex) []violation {
	var problems []violation

	ast.PreorderStack(root, nil, func(node ast.Node, parents []ast.Node) bool {
		symbol := outputSymbol(node, src.imports)

		switch helper := helpers.lookup(node); {
		case helper != "":
			symbol = helper
		case symbol == "dot import", processOutput.MatchString(symbol),
			rawWrite(symbol, node, parents, src.windows):
		default:
			return true
		}

		problems = append(problems, violation{node.Pos(), symbol})

		return true
	})

	return problems
}

func (h *helperIndex) lookup(node ast.Node) string {
	id, ok := node.(*ast.Ident)
	if !ok || h == nil || h.uses[id] == nil {
		return ""
	}

	return h.banned[h.uses[id].Pos()]
}

// A saved function value can bypass the descriptor check. Reject references
// unless we can inspect the first argument of a direct call.
func rawWrite(symbol string, node ast.Node, parents []ast.Node, windows bool) bool {
	switch symbol {
	case syscallWrite, "syscall.WriteFile",
		unixWrite, "golang.org/x/sys/windows.WriteFile":
	default:
		return false
	}

	if len(parents) == 0 {
		return true
	}

	call, ok := parents[len(parents)-1].(*ast.CallExpr)
	if !ok || call.Fun != node || len(call.Args) == 0 {
		return true
	}

	// Windows handles 1 and 2 have no special meaning.
	if symbol != unixWrite && (symbol != syscallWrite || windows) {
		return false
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
	name, ok := expr.(*ast.Ident)

	return ok && (name.Name == "int" || name.Name == "uintptr")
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

	file, err := parser.ParseFile(
		positions,
		filename,
		source,
		parser.SkipObjectResolution|parser.ParseComments,
	)
	if err != nil || file == nil {
		t.Fatal(err)

		return new(ast.File)
	}

	return file
}

func helperFixture(t *testing.T, positions *token.FileSet) *ast.File {
	t.Helper()

	return parseLayout(t, positions, "helper.go", `package helper
		import f "fmt"
		import "os"
		var Exit = os.Exit
		func Print() { f.Println("oops") }
		func Indirect() { Print() }
		func Safe() {}
		type Printer struct{}
		func (*Printer) Show() { f.Println("oops") }
		type Quiet struct{}
		func (Quiet) Show() {}
	`)
}

func TestStreamViolations(t *testing.T) {
	t.Parallel()

	positions := token.NewFileSet()
	helper := helperFixture(t, positions)

	const header = `package leaf
		import (
			s "syscall"
			"golang.org/x/sys/unix"
			w "golang.org/x/sys/windows"
			o "os"
			h "go.tbhb.dev/afakt/internal/helper"
		)
		func run() { `

	for _, testCase := range []struct{ body, want string }{
		{"s.Exit(1)", "syscall.Exit"},
		{"exit := unix.Exit; exit(2)", "golang.org/x/sys/unix.Exit"},
		{"w.Exit(1)", "golang.org/x/sys/windows.Exit"},
		{"s.Write(1, nil)", syscallWrite},
		{"unix.Write(2, nil)", unixWrite},
		{"w.WriteFile(w.Handle(1), []byte{}, new(uint32), nil)", ""},
		{"s.WriteFile(2, nil, new(uint32), nil)", ""},
		{"s.Write(s.Stdout, b)", "syscall.Stdout"},
		{"_ = s.Stderr", "syscall.Stderr"},
		{"unix.Write(unix.Stderr, nil)", "golang.org/x/sys/unix.Stderr"},
		{"_ = unix.Stdout", "golang.org/x/sys/unix.Stdout"},
		{"_ = w.Stdout", "golang.org/x/sys/windows.Stdout"},
		{"_ = w.Stderr", "golang.org/x/sys/windows.Stderr"},
		{"s.GetStdHandle(s.STD_OUTPUT_HANDLE)", "syscall.GetStdHandle"},
		{"w.GetStdHandle(w.STD_OUTPUT_HANDLE)", "golang.org/x/sys/windows.GetStdHandle"},
		{"write := s.Write; write(2, nil)", syscallWrite},
		{"s.Write(int(o.Stdout.Fd()), nil)", "os.Stdout"},
		{"unix.Write(int(o.Stderr.Fd()), nil)", "os.Stderr"},
		{"h.Print()", internalPath + "helper.Print calls fmt.Println"},
		{"s.Write(3, nil)", ""},
		{"h.Exit(1)", internalPath + "helper.Exit calls os.Exit"},
		{"var p h.Printer; p.Show()", internalPath + "helper.Show calls fmt.Println"},
		{"h.Quiet{}.Show(); h.Indirect(); h.Safe()", ""},
	} {
		const name = "cmd/leaf/leaf.go"

		file := parseLayout(t, positions, name, header+testCase.body+" }")
		helpers := bannedHelpers(t, positions, map[string]*ast.File{
			"helper/helper.go": helper,
			name:               file,
		})
		got := violations(file, sourceOf(t, name, file), helpers)

		if testCase.want == "" && len(got) == 0 {
			continue
		}

		if len(got) != 1 || got[0].symbol != testCase.want {
			t.Errorf("%s: got %v, want %q", testCase.body, got, testCase.want)
		}
	}
}

func TestStreamPackages(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"cmdutil/new.go", "support/output/new.go"} {
		positions := token.NewFileSet()
		file := parseLayout(t, positions, name, `package helper
			import "fmt"
			func Print() { fmt.Println("oops") }
		`)

		got := layoutViolations(t, positions, map[string]*ast.File{
			"cmd/leaf/leaf.go": parseLayout(t, positions, "leaf.go", "package leaf"),
			name:               file,
		})
		if len(got) != 1 || got[0].symbol != "fmt.Println" {
			t.Errorf("%s: got %v, want fmt.Println", name, got)
		}
	}
}

func TestWindowsHandles(t *testing.T) {
	t.Parallel()

	for name, tag := range map[string]string{
		"leaf_windows.go":       "",
		"leaf_windows_amd64.go": "",
		"leaf.go":               "//go:build windows && amd64\n\n",
	} {
		file := parseLayout(t, token.NewFileSet(), name, tag+`package leaf
			import "syscall"
			func run() { syscall.Write(1, nil) }
		`)
		if got := violations(file, sourceOf(t, name, file), nil); len(got) != 0 {
			t.Errorf("%s: unexpected violations %v", name, got)
		}
	}
}
