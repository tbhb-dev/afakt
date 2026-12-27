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

	// notWiring are the imports that only an adapter, a driver or an entry package needs.
	notWiring = regexp.MustCompile(`^(net|net/http|os|os/.*|io/fs|syscall|database/sql|` +
		`crypto/.*|golang\.org/x/(sys|term)(/.*)?|go\.temporal\.io/.*|oras\.land/.*|` +
		module + `internal/support/(faults|process))$`)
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
			found[breach] = "A composition root only connects parts. What talks to the outside " +
				"belongs in internal/adapter, and code for one system in internal/driver"
		}
	}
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
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			if node.Recv != nil {
				found[name+" has the method "+node.Name.Name] = "A method is behavior. Put it " +
					"into the use case in internal/app, or into the adapter that it completes"
			}
		case *ast.TypeSpec:
			if _, ok := node.Type.(*ast.InterfaceType); ok {
				found[name+" declares the interface "+node.Name.Name] = "An interface belongs to " +
					"the package that calls it, in internal/app or beside an adapter"
			}
		}

		return true
	})
}

func planted(text string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(text), Mode: 0, ModTime: time.Time{}, Sys: nil}
}

// Each planted file has the one breach, or none.
func TestPlanted(t *testing.T) {
	t.Parallel()

	const (
		wiring = "internal/bootstrap/p/p.go"
		first  = "internal/cmd/p/p/p.go"
	)

	for _, test := range []struct{ name, text, want string }{
		{wiring, `import "net/http"`, wiring + " imports net/http"},
		{wiring, `import "os/signal"`, wiring + " imports os/signal"},
		{wiring, `import "` + module + `internal/adapter/outbound/a"`, ""},
		{
			wiring, `import "` + module + `internal/support/faults"`,
			wiring + " imports internal/support/faults",
		},
		{wiring, "type t struct{}\nfunc (t) Run() {}", wiring + " has the method Run"},
		{wiring, "type i interface{ Run() }", wiring + " declares the interface i"},
		{"internal/bootstrap/p/p_test.go", `import "os"`, ""},
		{wiring, `import "` + module + `internal/bootstrap/q"`, ""},
		{
			"internal/bootstrap/p/p_test.go", `import "` + module + `internal/bootstrap/q"`,
			"internal/bootstrap/p/p_test.go imports internal/bootstrap/q",
		},
		{
			"internal/adapter/p/p_test.go", `import "` + module + `internal/bootstrap/q"`,
			"internal/adapter/p/p_test.go imports internal/bootstrap/q",
		},
		{"internal/bootstrap/p/p_internal_test.go", "type i interface{ Run() }", ""},
		{
			"internal/bootstrap/p/p_internal.go", "",
			"internal/bootstrap/p/p_internal.go is one file too many",
		},
		{
			"internal/bootstrap/q/q_internal_test.go", "",
			"internal/bootstrap/q/q_internal_test.go is one file too many",
		},
		{
			"internal/bootstrap/p/q_test.go", "",
			"internal/bootstrap/p/q_test.go is one file too many",
		},
		{first, `import "` + module + `internal/bootstrap/p"`, ""},
		{
			"internal/cmd/p/root/root.go", `import "` + module + `internal/bootstrap/p"`,
			"internal/cmd/p/root/root.go imports internal/bootstrap/p",
		},
	} {
		found, err := check(fstest.MapFS{
			"internal/bootstrap/q/q.go":      planted("package q\n"),
			"internal/bootstrap/q/q_test.go": planted("package q\n"),
			test.name:                        planted("package p\n" + test.text + "\n"),
		})
		if err != nil {
			t.Fatal(err)
		}

		got := strings.Join(slices.Collect(maps.Keys(found)), ", ")
		if got != test.want {
			t.Errorf("%s with %q: got %q, want %q", test.name, test.text, got, test.want)
		}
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

	_, err := check(fstest.MapFS{"cmd/p/main.go": planted("package main\n")})
	if !errors.Is(err, errMissing) {
		t.Errorf("without a composition root, got %v", err)
	}
}
