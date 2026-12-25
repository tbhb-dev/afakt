// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/rules/go/private/scratch"
)

// TestMain doubles as gobco. With FAKE_GOBCO_RC set it is a fake gobco: it
// checks that it was run with the arguments and environment the runner passes,
// and, with FAKE_GOBCO_FILES set, that those are the files (comma-separated)
// of the scratch copy of the package, writes FAKE_GOBCO_STATS to the file
// -stats names (when set) and exits with FAKE_GOBCO_RC.
func TestMain(m *testing.M) {
	if rc, ok := os.LookupEnv("FAKE_GOBCO_RC"); ok {
		os.Exit(fakeGobco(rc))
	}

	os.Exit(m.Run())
}

func fakeGobco(rc string) int {
	// A test that counts the runs names a file outside the scratch directory.
	if name := os.Getenv("FAKE_CALLS"); name != "" {
		_ = os.WriteFile(name, []byte("gobco\n"), 0o600)
	}

	args := os.Args[1:]
	if problem := misuse(args); problem != "" {
		fmt.Fprintf(os.Stderr, "fake gobco: %s\n", problem)

		return 3
	}

	if js, ok := os.LookupEnv("FAKE_GOBCO_STATS"); ok {
		if err := os.WriteFile(args[1], []byte(js), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "fake gobco: %v\n", err)

			return 3
		}
	}

	if rc == "0" {
		return 0
	}

	return 1
}

// misuse says what the runner got wrong, and is empty if it did nothing wrong.
func misuse(args []string) string {
	if len(args) != 3 || args[0] != "-stats" || args[2] != filepath.Join("p", "q") {
		return fmt.Sprintf("arguments %q", args)
	}
	// The working directory isn't checked: on Windows, rules_go's test
	// main changes it before TestMain runs. The smoke module's gobco_test
	// runs the real gobco in the module.
	if proxy := os.Getenv("GOPROXY"); proxy != "off" {
		return fmt.Sprintf("GOPROXY is %q", proxy)
	}

	if want, ok := os.LookupEnv("FAKE_GOBCO_FILES"); ok {
		// The statistics file is in the scratch directory, next to mod.
		pkg := filepath.Join(filepath.Dir(args[1]), "mod", "p", "q")
		entries, err := os.ReadDir(pkg)

		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}

		if got := strings.Join(names, ","); err != nil || got != want {
			return fmt.Sprintf("the package has %q (%v), want %q", got, err, want)
		}
	}

	return ""
}

func TestRead(t *testing.T) {
	t.Parallel()

	got := read([]condition{
		{"p/a.go:3:5", "x > 1", 4, 2},
		{"p/a.go:9:5", "y", 1, 0},
		{"p/b.go:2:2", `s == "a"`, 0, 7},
		{"p/b.go:8:4", "z", 0, 0},
		{"p/c.go:1:1", "w", 0, 1},
	}, "go/")

	want := result{
		covered: 2 + 1 + 1 + 0 + 1,
		total:   10,
		uncovered: []string{
			`go/p/a.go:9:5: condition "y" was once true but never false`,
			`go/p/b.go:2:2: condition "s == \"a\"" was 7 times false but never true`,
			`go/p/b.go:8:4: condition "z" was never evaluated`,
			`go/p/c.go:1:1: condition "w" was once false but never true`,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		c    condition
		want string
	}{
		{condition{TrueCount: 3}, "was 3 times true but never false"},
		{condition{FalseCount: 1}, "was once false but never true"},
		{condition{}, "was never evaluated"},
	} {
		if got := describe(tc.c); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestFormat(t *testing.T) {
	t.Parallel()

	got := result{
		covered:   3,
		total:     4,
		uncovered: []string{"a.go:1:1: condition \"x\" was never evaluated"},
	}.format()

	want := "covered=3\ntotal=4\nuncovered=a.go:1:1: condition \"x\" was never evaluated\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func config(t *testing.T) runConfig {
	t.Helper()
	dir := t.TempDir()

	goMod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(dir, "manifest")
	if err := os.WriteFile(manifest, []byte("mod\t"+goMod+"\tgo.mod\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	return runConfig{
		gobco:    self,
		goBin:    filepath.Join("sdk", "bin", "go"),
		manifest: manifest,
		prefix:   "mod/",
		pkg:      "p/q",
		report:   filepath.Join(dir, "report"),
	}
}

// otherGOOS is an operating system the tests are not running on.
func otherGOOS() string {
	if runtime.GOOS == "windows" {
		return "linux"
	}

	return "windows"
}

// source writes a Go file named name, holding text, to a new directory and
// returns its path.
func source(t *testing.T, name, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// The fixtures: a file every platform builds, and files no platform the
// tests run on builds, which would not compile if gobco saw them.
const (
	plain   = "package q\n\nfunc Positive(n int) bool { return n > 0 }\n"
	unbuilt = "package q\n\nvar _ = undefined\n"
	ignored = "//go:build ignore\n\n" + unbuilt
)

func TestBuildable(t *testing.T) {
	t.Parallel()

	entry := func(role, dir, name, text string) scratch.Entry {
		return scratch.Entry{Role: role, Src: source(t, name, text), Rel: dir + "/" + name}
	}
	entries := []scratch.Entry{
		{Role: scratch.RoleMod, Src: "go.mod", Rel: "go.mod"},
		entry(scratch.RoleMut, "p/q", "q.go", plain),
		entry(scratch.RoleMut, "p/q", "ignored.go", ignored),
		entry(scratch.RoleMut, "p/q", "cgo.go", "//go:build cgo\n\n"+unbuilt),
		entry(scratch.RoleTest, "p/q", "q_"+otherGOOS()+"_test.go", unbuilt),
		entry(
			scratch.RoleTest,
			"p/q",
			"here_test.go",
			"//go:build "+runtime.GOOS+"\n\npackage q\n",
		),
		entry(
			scratch.RoleTest,
			"p/q",
			"not_here_test.go",
			"//go:build !"+runtime.GOOS+"\n\n"+unbuilt,
		),
		// Another package's files go as they are: gobco's importer
		// applies their constraints itself.
		entry(scratch.RoleDep, "p/dep", "dep.go", ignored),
	}

	got, err := buildable(entries)
	if err != nil {
		t.Fatal(err)
	}

	rels := make([]string, 0, len(got))
	for _, e := range got {
		rels = append(rels, e.Rel)
	}

	want := []string{"go.mod", "p/q/q.go", "p/q/here_test.go", "p/dep/dep.go"}
	if !reflect.DeepEqual(rels, want) {
		t.Errorf("kept %q, want %q", rels, want)
	}
}

func TestRun(t *testing.T) {
	t.Setenv("FAKE_GOBCO_RC", "0")
	t.Setenv(
		"FAKE_GOBCO_STATS",
		`[{"Start": "p/q/q.go:4:9", "Code": "n > 0", "TrueCount": 2, "FalseCount": 0}]`,
	)
	t.Setenv("FAKE_GOBCO_FILES", "q.go")
	c := config(t)
	other := "q_" + otherGOOS() + ".go"

	manifest := "mod\t" + filepath.Join(filepath.Dir(c.manifest), "go.mod") + "\tgo.mod\n" +
		"mut\t" + source(t, "q.go", plain) + "\tp/q/q.go\n" +
		"mut\t" + source(t, other, unbuilt) + "\tp/q/" + other + "\n" +
		"test\t" + source(t, "ignored_test.go", ignored) + "\tp/q/ignored_test.go\n"
	if err := os.WriteFile(c.manifest, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	got, out, err := run(t.Context(), c)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	want := result{
		covered:   1,
		total:     2,
		uncovered: []string{`mod/p/q/q.go:4:9: condition "n > 0" was 2 times true but never false`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestRunRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		rc, stats string
		hasStats  bool
		want      string
	}{
		"failing tests":        {"1", `[]`, true, "gobco p/q: exit status 1"},
		"nothing instrumented": {"0", "", false, "nothing to instrument in p/q"},
		"unreadable stats":     {"0", `{`, true, "unreadable statistics"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("FAKE_GOBCO_RC", tc.rc)

			if tc.hasStats {
				t.Setenv("FAKE_GOBCO_STATS", tc.stats)
			}

			_, out, err := run(t.Context(), config(t))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err is %v, want it to contain %q\n%s", err, tc.want, out)
			}
		})
	}
}

func TestRunRejectsAMissingManifest(t *testing.T) {
	t.Parallel()

	c := config(t)

	c.manifest = filepath.Join(t.TempDir(), "absent")
	if _, _, err := run(t.Context(), c); err == nil {
		t.Error("a missing manifest was read")
	}
}

func TestRunRejectsAnUnreadableSource(t *testing.T) {
	t.Parallel()

	c := config(t)

	absent := filepath.Join(t.TempDir(), "absent.go")
	if err := os.WriteFile(
		c.manifest,
		[]byte("mut\t"+absent+"\tp/q/absent.go\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	if _, _, err := run(t.Context(), c); err == nil {
		t.Error("a missing source was read")
	}
}

func runnerArgs(c runConfig) []string {
	return []string{
		"-gobco", c.gobco, "-go", c.goBin, "-manifest", c.manifest,
		"-prefix", c.prefix, "-pkg", c.pkg, "-report", c.report,
	}
}

// Bazel would cache a report, so a run that shows nothing must not leave one.
func TestRunMainWritesNoReport(t *testing.T) {
	for name, env := range map[string]map[string]string{
		// Statistics that would make a report if the exit status didn't count.
		"failing tests":        {"FAKE_GOBCO_RC": "1", "FAKE_GOBCO_STATS": `[]`},
		"nothing instrumented": {"FAKE_GOBCO_RC": "0"},
	} {
		t.Run(name, func(t *testing.T) {
			for key, value := range env {
				t.Setenv(key, value)
			}

			c := config(t)
			if rc := runMain(t.Context(), runnerArgs(c), os.Stderr); rc != 1 {
				t.Errorf("exit %d, want 1", rc)
			}

			if _, err := os.Stat(c.report); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("there is a report: %v", err)
			}
		})
	}
}

func TestRunMain(t *testing.T) {
	t.Setenv("FAKE_GOBCO_RC", "0")
	t.Setenv(
		"FAKE_GOBCO_STATS",
		`[{"Start": "p/q/q.go:4:9", "Code": "n > 0", "TrueCount": 2, "FalseCount": 1}]`,
	)
	c := config(t)

	args := runnerArgs(c)
	if rc := runMain(t.Context(), args, os.Stderr); rc != 0 {
		t.Fatalf("exit %d", rc)
	}

	data, err := os.ReadFile(c.report)
	if err != nil || string(data) != "covered=2\ntotal=2\n" {
		t.Errorf("report is %q, %v", data, err)
	}

	if rc := runMain(t.Context(), args[:4], os.Stderr); rc != 2 {
		t.Errorf("missing flags exit %d, want 2", rc)
	}

	if rc := runMain(t.Context(), []string{"-nope"}, os.Stderr); rc != 2 {
		t.Errorf("a bad flag exits %d, want 2", rc)
	}
}

// late is a context that has ended for whoever asks Err and for nobody else.
// Its Done is nil, so a command starts and finishes, and the stop comes after.
type late struct{ context.Context } //nolint:containedctx // It is a context.

func (late) Err() error { return context.Canceled }

//nolint:paralleltest // requireStopped changes the environment.
func TestRunMainStopped(t *testing.T) {
	t.Run("command stopped", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		requireStopped(ctx, t, "", "gobco: gobco p/q: context canceled")
	})
	t.Run("stopped afterward", func(t *testing.T) {
		requireStopped(late{t.Context()}, t, "gobco\n", "stopped before the report")
	})
}

// temporary makes a new directory the system's temporary one, and returns the
// check that nothing is left in it.
func temporary(t *testing.T) func() {
	t.Helper()

	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}

	return func() {
		t.Helper()

		if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
			t.Errorf("the scratch directory is left: %v, %v", left, err)
		}
	}
}

// requireStopped runs the tool under ctx, which has ended, and requires the
// commands it ran to be calls, the failure to say want and no report.
func requireStopped(ctx context.Context, t *testing.T, calls, want string) {
	t.Helper()
	// With it, rules_go runs the fake in a second process, which a stop
	// wouldn't reach. Setenv first restores it afterward.
	t.Setenv("XML_OUTPUT_FILE", "")

	if err := os.Unsetenv("XML_OUTPUT_FILE"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FAKE_GOBCO_RC", "0")
	t.Setenv(
		"FAKE_GOBCO_STATS",
		`[{"Start": "p/q/q.go:4:9", "Code": "n > 0", "TrueCount": 2, "FalseCount": 1}]`,
	)
	c := config(t)
	record := filepath.Join(t.TempDir(), "calls")
	t.Setenv("FAKE_CALLS", record)

	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stderr.Close() }()

	requireEmpty := temporary(t)

	if rc := runMain(ctx, runnerArgs(c), stderr); rc != 1 {
		t.Errorf("exit %d, want 1", rc)
	}

	if got, err := os.ReadFile(stderr.Name()); !strings.Contains(string(got), want) {
		t.Errorf("stderr is %q, %v; want %q in it", got, err, want)
	}

	if _, err := os.Stat(c.report); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("there is a report: %v", err)
	}
	// No file means that no command started.
	if got, _ := os.ReadFile(record); string(got) != calls {
		t.Errorf("commands run: %q, want %q", got, calls)
	}

	requireEmpty()
}
