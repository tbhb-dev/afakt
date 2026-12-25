// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package scratch_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/rules/go/private/scratch"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestReadManifest(t *testing.T) {
	t.Parallel()

	name := write(t, t.TempDir(), "manifest", "mut\tbazel-out/a.go\tp/a.go\ndep\tq.go\tq/q.go\n")

	got, err := scratch.ReadManifest(name)
	if err != nil {
		t.Fatal(err)
	}

	want := []scratch.Entry{
		{Role: scratch.RoleMut, Src: "bazel-out/a.go", Rel: "p/a.go"},
		{Role: scratch.RoleDep, Src: "q.go", Rel: "q/q.go"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReadManifestRejects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if _, err := scratch.ReadManifest(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing manifest was read")
	}

	if _, err := scratch.ReadManifest(write(t, dir, "bad", "mut\tonly-two\n")); err == nil {
		t.Error("a line of two fields was read")
	}
}

func TestNewCopiesTheModuleAndIsolatesGo(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	entries := []scratch.Entry{
		{Role: scratch.RoleMod, Src: write(t, src, "go.mod", "module m\n"), Rel: "go.mod"},
		{Role: scratch.RoleMut, Src: write(t, src, "a.go", "package p\n"), Rel: "p/a.go"},
	}

	w, err := scratch.New("scratch-test-", entries, filepath.Join("sdk", "bin", "go"), "")
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(w.Mod, "p", "a.go"))
	if err != nil || string(got) != "package p\n" {
		t.Errorf("p/a.go is %q, %v", got, err)
	}

	for _, sub := range []string{"home", "tmp"} {
		if st, err := os.Stat(filepath.Join(w.Dir, sub)); err != nil || !st.IsDir() {
			t.Errorf("%s is missing: %v", sub, err)
		}
	}

	if !strings.Contains(strings.Join(w.Env, "\n"), "GOPROXY=off") {
		t.Errorf("modules are not offline: %v", w.Env)
	}

	w.Close()

	if _, err := os.Stat(w.Dir); !os.IsNotExist(err) {
		t.Errorf("Close left %s: %v", w.Dir, err)
	}
}

func TestNewPointsReplaceAtSiblings(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	entries := []scratch.Entry{
		{
			Role: scratch.RoleMod,
			Src:  write(t, src, "go.mod", "module m\n\nreplace s => ../s\n"),
			Rel:  "go.mod",
		},
		{Role: scratch.RoleMod, Src: write(t, src, "s.mod", "module s\n"), Rel: "../s/go.mod"},
	}

	w, err := scratch.New("scratch-test-", entries, "go", "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	got, err := os.ReadFile(filepath.Join(w.Mod, "go.mod"))

	want := "module m\n\nreplace s => " + filepath.ToSlash(w.Dir) + "/s\n"
	if err != nil || string(got) != want {
		t.Errorf("go.mod is %q, %v; want %q", got, err, want)
	}

	if _, err := os.Stat(filepath.Join(w.Dir, "s", "go.mod")); err != nil {
		t.Errorf("the sibling is not next to the module: %v", err)
	}
}

func TestNewKeepsGoModWithoutSiblings(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	mod := "module m\n\nreplace s => ../s\n"

	w, err := scratch.New(
		"scratch-test-",
		[]scratch.Entry{{Role: scratch.RoleMod, Src: write(t, src, "go.mod", mod), Rel: "go.mod"}},
		"go",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if got, err := os.ReadFile(filepath.Join(w.Mod, "go.mod")); err != nil || string(got) != mod {
		t.Errorf("go.mod is %q, %v; want it unchanged", got, err)
	}
}

func TestNewRejectsAMissingSource(t *testing.T) {
	t.Parallel()

	entries := []scratch.Entry{
		{Role: scratch.RoleMod, Src: filepath.Join(t.TempDir(), "absent"), Rel: "go.mod"},
	}
	if _, err := scratch.New("scratch-test-", entries, "go", ""); err == nil {
		t.Error("a missing source was copied")
	}
}

func TestCommandCollectsOutput(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	cmd := scratch.Command("go", []string{"version"}, t.TempDir(), os.Environ(), &out)
	if err := cmd.Run(); err != nil {
		t.Skipf("no go command to run: %v", err)
	}

	if !strings.HasPrefix(out.String(), "go version") {
		t.Errorf("output is %q", out.String())
	}
}

func TestEnviron(t *testing.T) {
	t.Parallel()

	env := scratch.Environ(
		[]string{"PATH=/usr/bin", "GOFLAGS=-mod=vendor", "CGO_ENABLED=1", "LANG=C"},
		filepath.Join("sdk", "bin", "go"),
		"w",
		"",
	)
	got := map[string]string{}

	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if _, dup := got[k]; dup {
			t.Errorf("%s set twice", k)
		}

		got[k] = v
	}

	for k, want := range map[string]string{
		"PATH":        filepath.Join("sdk", "bin") + string(os.PathListSeparator) + "/usr/bin",
		"GOROOT":      "sdk",
		"GOFLAGS":     "-modcacherw",
		"GOPROXY":     "off",
		"CGO_ENABLED": "0",
		"LANG":        "C",
	} {
		if got[k] != want {
			t.Errorf("%s=%q, want %q", k, got[k], want)
		}
	}

	if scratch.PathOf(env) != got["PATH"] {
		t.Errorf("PathOf is %q", scratch.PathOf(env))
	}

	if scratch.FileURL("/p/proxy") != "file:///p/proxy" {
		t.Error(scratch.FileURL("/p/proxy"))
	}

	if !strings.HasPrefix(scratch.FileURL(`C:\p\proxy`), "file:///") {
		t.Error(scratch.FileURL(`C:\p\proxy`))
	}
}
