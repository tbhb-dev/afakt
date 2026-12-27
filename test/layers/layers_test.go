// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package layers_test keeps code in the layer that it belongs to, where the
// import lists in .go-arch-lint.yml can't tell. It reads the Go files, and
// compiles nothing.
package layers_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	module = "go.tbhb.dev/afakt/"
	list   = "test/layers/exceptions.yaml"
	// where is the end of each message.
	where = "See \"A place for new code\" in " +
		"docs/src/content/docs/knowledge/engineering/architecture/05-building-block-view.md"
)

var errMissing = errors.New("the test's data is missing")

var (
	skipped = regexp.MustCompile(
		`^(vendor|rules|node_modules|bazel-[^/]*)$|(^|/)(testdata|\.[^/]+)$`,
	)
	root = regexp.MustCompile(`^internal/bootstrap(/|$)`)

	// notWiring are the imports that only an adapter, a driver or an entry package uses.
	notWiring = regexp.MustCompile(`^(net|net/http|os|os/.*|io/fs|syscall|database/sql|` +
		`crypto/.*|golang\.org/x/(sys|term)(/.*)?|go\.temporal\.io/.*|oras\.land/.*|` +
		module + `internal/support/(faults|process))$`)

	// passed are the types of those imports that a root may name, to pass a value on.
	passed = regexp.MustCompile(`^(net/http\.RoundTripper|` +
		`internal/support/faults\.(Telemetry|LogReporter))$`)

	// version is the last part of a module's path that isn't its package's name.
	version = regexp.MustCompile(`/v[0-9]+$`)

	domain   = regexp.MustCompile(`^internal/domain(/|$)`)
	commands = regexp.MustCompile(`^(cmd|internal/cmd|internal/cmdutil)(/|$)`)
	outside  = regexp.MustCompile(`^internal/(adapter|driver)(/|$)`)

	// reaching are the packages whose types in a method mean that it reaches outside.
	reaching = regexp.MustCompile(`^(context|io|io/fs|net|net/http|os)$`)
)

// exception is a group of files that broke a rule before this test, and how.
type exception struct {
	Reason string              `yaml:"reason"`
	Files  map[string][]string `yaml:"files"`
}

func (group exception) breaches() []string {
	var all []string

	for file, breaches := range group.Files {
		for _, what := range breaches {
			all = append(all, file+" "+what)
		}
	}

	return all
}

func TestLayers(t *testing.T) {
	t.Parallel()

	// Bazel puts the repository's files two folders up.
	repository := os.DirFS("../..")

	found, err := check(repository)
	if err != nil {
		t.Fatal(err)
	}

	data, err := fs.ReadFile(repository, list)
	if err != nil {
		t.Fatal(err)
	}

	problems, err := compare(found, data)
	if err != nil {
		t.Fatal(err)
	}

	for _, problem := range problems {
		t.Error(problem)
	}
}

// compare returns the breaches that the list lacks, and the lines of the list that
// no longer apply.
func compare(found map[string]string, data []byte) ([]string, error) {
	var groups []exception

	err := yaml.Unmarshal(data, &groups)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", list, err)
	}

	known, problems := map[string]bool{}, []string{}

	for _, group := range groups {
		if group.Reason == "" {
			problems = append(problems, "a group in "+list+" has no reason")
		}

		for _, breach := range group.breaches() {
			if found[breach] == "" || known[breach] {
				problems = append(problems, breach+": take this off "+list)
			}

			known[breach] = true
		}
	}

	for _, breach := range slices.Sorted(maps.Keys(found)) {
		if !known[breach] {
			problems = append(problems, fmt.Sprintf("%s. %s. %s. Don't add it to %s: that list "+
				"only gets shorter", breach, found[breach], where, list))
		}
	}

	slices.Sort(problems)

	return problems, nil
}

// check returns each breach, and where the code belongs instead.
func check(repository fs.FS) (map[string]string, error) {
	names, err := goFiles(repository)
	if err != nil {
		return nil, err
	}

	// A test that reads nothing would pass.
	if !slices.ContainsFunc(names, root.MatchString) {
		return nil, errMissing
	}

	found := map[string]string{}

	for _, name := range names {
		file, err := parse(repository, name)
		if err != nil {
			return nil, err
		}

		checkFile(found, name, file)

		if root.MatchString(name) {
			checkRoot(found, names, name)
		}
	}

	return found, nil
}

func goFiles(repository fs.FS) ([]string, error) {
	var names []string

	err := fs.WalkDir(repository, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && name != "." && skipped.MatchString(name):
			return fs.SkipDir
		case !entry.IsDir() && path.Ext(name) == ".go":
			names = append(names, name)
		}

		return nil
	})

	return names, err //nolint:wrapcheck // It names the file.
}

func parse(repository fs.FS, name string) (*ast.File, error) {
	data, err := fs.ReadFile(repository, name)
	if err != nil {
		return nil, err //nolint:wrapcheck // It names the file.
	}

	//nolint:wrapcheck // It names the file.
	return parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
}

func checkFile(found map[string]string, name string, file *ast.File) {
	test := strings.HasSuffix(name, "_test.go")

	checkImports(found, name, file, test)

	// A test may declare what it needs.
	if root.MatchString(name) && !test {
		checkBehavior(found, name, file)
	}

	if domain.MatchString(name) && !test {
		checkDomain(found, name, file)
	}
}

// checkRoot allows at most one file and one test for each composition root.
func checkRoot(found map[string]string, names []string, name string) {
	own := path.Join(path.Dir(name), path.Base(path.Dir(name)))
	inside := own + "_internal_test.go"

	if !slices.Contains([]string{own + ".go", own + "_test.go", inside}, name) ||
		name == inside && slices.Contains(names, own+"_test.go") {
		found[name+" is one file too many"] = "A composition root is one file and one test, " +
			"both with the package's name. Put the rest into the layer that owns it"
	}

	if !slices.ContainsFunc(names, func(other string) bool {
		return path.Dir(other) == path.Dir(name) && !strings.HasSuffix(other, "_test.go")
	}) {
		found[own+".go is missing"] = "A package of internal/bootstrap builds a program. Put " +
			"a test without one beside the code that it's about"
	}
}

func checkImports(found map[string]string, name string, file *ast.File, test bool) {
	for _, imported := range file.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			continue // The parser accepted it.
		}

		local, _ := strings.CutPrefix(what, module)
		breach := name + " imports " + local

		switch {
		case root.MatchString(local) && !mayCompose(name, local, test):
			found[breach] = "Only the entry package internal/cmd/<binary>/<binary> uses a " +
				"composition root, or another root whose program has the same parts. Take the parts " +
				"that you need as arguments"
		case test: // It may use what it needs.
		case root.MatchString(name) && notWiring.MatchString(what):
			checkUses(found, name, file, imported, local)
		case commands.MatchString(name) && outside.MatchString(local):
			found[breach] = "A command doesn't pick adapters or drivers. Its composition root in " +
				"internal/bootstrap does"
		}
	}
}

// checkUses names each thing that a composition root takes from an import, so that
// an exception for one doesn't cover the next.
func checkUses(
	found map[string]string, name string, file *ast.File, imported *ast.ImportSpec, what string,
) {
	const advice = "A composition root only connects parts. What talks to the outside " +
		"belongs in internal/adapter, and code for one system in internal/driver"

	called := nameOf(imported, what)

	var used bool

	ast.Inspect(file, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			from, ok := selector.X.(*ast.Ident)
			use := what + "." + selector.Sel.Name

			if ok && from.Name == called {
				used = true

				if !passed.MatchString(use) {
					found[name+" uses "+use] = advice
				}
			}
		}

		return true
	})

	// The package has another name than its path, or the file imports it with a dot.
	if !used {
		found[name+" imports "+what] = advice
	}
}

// nameOf returns what a file calls a package that it imports.
func nameOf(imported *ast.ImportSpec, what string) string {
	if imported.Name != nil {
		return imported.Name.Name
	}

	return path.Base(version.ReplaceAllString(what, ""))
}

// mayCompose says whether a file may import a composition root. The test of a root
// may import only that root.
func mayCompose(name, imported string, test bool) bool {
	folder := path.Dir(name)

	if strings.HasPrefix(name, "test/") || folder == imported || root.MatchString(name) && !test {
		return true
	}

	return path.Dir(path.Dir(folder)) == "internal/cmd" &&
		path.Base(folder) == path.Base(path.Dir(folder))
}

// checkBehavior looks for a method or an interface in a composition root.
func checkBehavior(found map[string]string, name string, file *ast.File) {
	for _, declared := range file.Decls {
		where := "a declaration"

		if function, ok := declared.(*ast.FuncDecl); ok {
			where = function.Name.Name

			if function.Recv != nil {
				where = receiver(function) + "." + where
				found[name+" has the method "+where] = "A method is behavior. Put it into the " +
					"use case in internal/app, or into the adapter that it completes"
			}
		}

		ast.Inspect(declared, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.TypeSpec:
				where = node.Name.Name
			case *ast.InterfaceType:
				// Every value has the type interface{}, so it asks for nothing.
				if node.Methods.NumFields() > 0 {
					found[name+" declares an interface in "+where] = "An interface belongs to " +
						"the package that calls it, in internal/app or beside an adapter"
				}
			}

			return true
		})
	}
}

// receiver names the type of a method, without its pointer or type parameters.
func receiver(function *ast.FuncDecl) string {
	var name string

	ast.Inspect(function.Recv.List[0].Type, func(node ast.Node) bool {
		if identifier, ok := node.(*ast.Ident); ok && name == "" {
			name = identifier.Name
		}

		return name == ""
	})

	return name
}

// checkDomain looks for an interface with a method that reaches outside.
func checkDomain(found map[string]string, name string, file *ast.File) {
	var names []string

	for _, imported := range file.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		if err != nil || !reaching.MatchString(what) {
			continue
		}

		names = append(names, nameOf(imported, what))

		if nameOf(imported, what) == "." {
			found[name+" imports "+what+" with a dot"] = "The test can't see then whether an " +
				"interface reaches outside. Import it by its name"
		}
	}

	where := "a declaration"

	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			where = node.Name.Name
		case *ast.TypeSpec:
			where = node.Name.Name
		case *ast.InterfaceType:
			if reaches(node, names) {
				found[name+" declares an interface in "+where] = "The domain doesn't reach " +
					"outside. Declare the interface beside the use case in internal/app that calls it"
			}
		}

		return true
	})
}

func reaches(in ast.Node, names []string) bool {
	var found bool

	ast.Inspect(in, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			from, ok := selector.X.(*ast.Ident)
			found = found || ok && slices.Contains(names, from.Name)
		}

		return !found
	})

	return found
}

// planted is a file, and the one breach that it has, or none.
type planted struct{ name, text, want string }

func (test planted) check(t *testing.T) {
	t.Helper()

	found, err := check(fstest.MapFS{
		"internal/bootstrap/q/q.go":      source("package q\n"),
		"internal/bootstrap/q/q_test.go": source("package q\n"),
		test.name:                        source("package q\n" + test.text + "\n"),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := test.want
	if want != "" && !strings.HasPrefix(want, "internal/") {
		want = test.name + " " + want
	}

	got := strings.Join(slices.Collect(maps.Keys(found)), ", ")
	if got != want {
		t.Errorf("%s with %q: got %q, want %q", test.name, test.text, got, want)
	}
}

func source(text string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(text), Mode: 0, ModTime: time.Time{}, Sys: nil}
}

// Each planted file has the one breach, or none.
func TestCompositionRoots(t *testing.T) {
	t.Parallel()

	const (
		wiring   = "internal/bootstrap/q/q.go"
		itsTest  = "internal/bootstrap/q/q_test.go"
		first    = "internal/cmd/p/p/p.go"
		faults   = `import "` + module + "internal/support/faults\"\n"
		http     = "import h \"net/http\"\n"
		tooMany  = "is one file too many"
		anothers = `import "` + module + `internal/bootstrap/p"`
		borrows  = "imports internal/bootstrap/p"
	)

	for _, test := range []planted{
		{wiring, `import "` + module + `internal/adapter/outbound/a"`, ""},
		{wiring, http + "type source struct{ transport h.RoundTripper }", ""},
		{wiring, http + "var get = h.Get", "uses net/http.Get"},
		{wiring, faults + "func f(*faults.Telemetry, faults.LogReporter) {}", ""},
		{wiring, faults + "var f faults.Fault", "uses internal/support/faults.Fault"},
		{wiring, `import . "os"`, "imports os"},
		{wiring, "import \"oras.land/oras-go/v2\"\nvar c = oras.Copy", "imports oras.land/oras-go/v2"},
		{wiring, "type t[V any] struct{}\nfunc (*t[V]) Run() {}", "has the method t.Run"},
		{wiring, "type i interface{ Run() }", "declares an interface in i"},
		{wiring, "func f(interface{ Run() }) {}", "declares an interface in f"},
		{wiring, "func f(interface{}) {}", ""},
		{wiring, anothers, ""},
		{itsTest, "import \"os\"\ntype i interface{ Run() }", ""},
		{itsTest, anothers, borrows},
		{"internal/adapter/p/p_test.go", anothers, borrows},
		{"internal/bootstrap/q/q_internal.go", "", tooMany},
		{"internal/bootstrap/q/q_internal_test.go", "", tooMany},
		{"internal/bootstrap/q/p_test.go", "", tooMany},
		{"internal/bootstrap/p/p_test.go", "", "internal/bootstrap/p/p.go is missing"},
		{first, anothers, ""},
		{"internal/cmd/p/root/root.go", anothers, borrows},
	} {
		test.check(t)
	}
}

func TestOtherLayers(t *testing.T) {
	t.Parallel()

	const (
		inner    = "internal/domain/p/p.go"
		declares = "declares an interface in i"
		adapter  = `import "` + module + `internal/adapter/outbound/a"`
	)

	for _, test := range []planted{
		{"internal/cmd/p/p/p.go", adapter, "imports internal/adapter/outbound/a"},
		{"internal/cmd/p/p/p_test.go", adapter, ""},
		{inner, "type i interface{ Name() string }", ""},
		{inner, "import \"io\"\ntype i interface{ Read(io.Reader) }", declares},
		{inner, "import s \"io\"\ntype i interface{ Read(s.Reader) }", declares},
		{inner, "import \"io\"\nfunc f(interface{ Read(io.Reader) }) {}", "declares an interface in f"},
		{inner, "import . \"io\"\ntype i interface{ Read(Reader) }", "imports io with a dot"},
		{inner, "import io \"fmt\"\ntype i interface{ Read(io.Stringer) }", ""},
		{"internal/app/p/p.go", "import \"io\"\ntype i interface{ Read(io.Reader) }", ""},
	} {
		test.check(t)
	}
}

// The list has to match exactly, and the test needs files to read.
func TestList(t *testing.T) {
	t.Parallel()

	found := map[string]string{"a.go imports os": "Move it"}

	for _, test := range []struct{ data, want string }{
		{"- {reason: later, files: {a.go: [imports os]}}", ""},
		{"[]", "a.go imports os. Move it."},
		{
			"- {reason: later, files: {a.go: [imports os], b.go: [imports os]}}",
			"b.go imports os: take",
		},
		{"- {reason: later, files: {a.go: [imports os, imports os]}}", "a.go imports os: take"},
		{"- {files: {a.go: [imports os]}}", "has no reason"},
	} {
		problems, err := compare(found, []byte(test.data))
		if err != nil {
			t.Fatal(err)
		}

		got := strings.Join(problems, "\n")
		if len(problems) > 1 || (got == "") != (test.want == "") ||
			!strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.data, got, test.want)
		}
	}

	_, err := check(fstest.MapFS{"cmd/p/main.go": source("package main\n")})
	if !errors.Is(err, errMissing) {
		t.Errorf("without a composition root, got %v", err)
	}
}
