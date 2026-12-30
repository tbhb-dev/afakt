// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lintpackages_test

import (
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/lintpackages"
)

const (
	all      = "all"
	onlyRoot = "only:"
	onlyA    = "only:a"
	head     = "HEAD"
	aFile    = "a/a.go"
	apiFile  = "api/defs.bzl"
)

type files map[string]string

// base is the repository before each change.
func base() files {
	tree := files{
		aFile:       "package a\n\nimport (\n\t\"example.com/dep/sub\"\n)\n",
		"b/b.go":    "package b\n\n// \"example.com/dep\"\nimport d2 \"example.com/dep2\"\n",
		goMod:       module,
		moduleBazel: statements,

		"vendor/dep/dep.go": "package dep\n\nimport \"example.com/ind\"\n",
	}

	for _, name := range []string{
		"BUILD.bazel", "a/BUILD.bazel", "api/BUILD.bazel", apiFile, "b/BUILD.bazel",
		"b/testdata/x", "vendor/BUILD.bazel", "vendor/dep/BUILD.bazel", "old/BUILD", "old/x",
	} {
		tree[name] = ""
	}

	return tree
}

type repo struct {
	t   *testing.T
	dir string
}

func (r repo) git(args ...string) {
	r.t.Helper()

	//nolint:gosec // The arguments come from this test.
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir

	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")

	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r repo) write(tree files) {
	r.t.Helper()

	for name, text := range tree {
		file := filepath.Join(r.dir, filepath.FromSlash(name))

		err := os.MkdirAll(filepath.Dir(file), 0o700)
		if err != nil {
			r.t.Fatal(err)
		}

		err = os.WriteFile(file, []byte(text), 0o600)
		if err != nil {
			r.t.Fatal(err)
		}
	}
}

func newRepo(t *testing.T, tree files) repo {
	t.Helper()

	made := repo{t, t.TempDir()}
	made.git("init", "-q")
	made.write(tree)
	made.git("add", "-A")
	made.git("commit", "-q", "-m", "base")

	return made
}

type selection struct {
	change files
	want   string
}

// pathCases change files whose path decides.
func pathCases() map[string]selection {
	return map[string]selection{
		"a Go file": {files{aFile: "package a\n"}, onlyA},
		"test data and a new folder": {
			files{"b/testdata/x": "1", "c/BUILD.bazel": "", "c/c.go": ""},
			"only:b,c",
		},
		"a build file":          {files{"a/BUILD.bazel": "#"}, onlyA},
		"a file named BUILD":    {files{"old/x": "1"}, "only:old"},
		"the root's build file": {files{"BUILD.bazel": "#"}, onlyRoot},
		"no Go file":            {files{apiFile: "#"}, "only:api"},
		"go.sum":                {files{"go.sum": "1"}, onlyRoot},
		"vendored code":         {files{"vendor/dep/.golangci.yml": ""}, onlyRoot},
		"a name with a comma":   {files{"a/x,y": ""}, all},
		"a name with an umlaut": {files{"a/ü.go": ""}, onlyA},
		"nothing":               {files{}, all},

		".bazelrc":             {files{".bazelrc": "1"}, all},
		".bazelversion":        {files{".bazelversion": "1"}, all},
		"Bazel's preset":       {files{"rules/preset.bazelrc": "1"}, all},
		"the linter's file":    {files{".golangci.yml": "1"}, all},
		"the lint targets":     {files{"lint.bzl": "1"}, all},
		"the selection's rule": {files{"files.bzl": "1"}, all},
		"the Go rules":         {files{"rules/go/private/tools.bzl": "1"}, all},
		"this package":         {files{"internal/lintpackages/a.go": "1"}, all},
		"its program":          {files{"cmd/lint-packages/main.go": "1"}, all},
		"another linter file":  {files{"a/.golangci.yml": "1"}, onlyA},
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()

	cases := pathCases()
	maps.Copy(cases, moduleCases())
	maps.Copy(cases, bazelCases())

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			changed := newRepo(t, base())
			changed.write(test.change)

			// The base is the root of the repository, wherever the command starts.
			got := lintpackages.Select(
				t.Context(),
				filepath.Join(changed.dir, "a"),
				head,
				io.Discard,
			)
			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

// A moved file counts in both of its packages, and a branch from where it began.
func TestSelectCommits(t *testing.T) {
	t.Parallel()

	moved := newRepo(t, base())
	moved.git("branch", "main")
	moved.git("mv", aFile, "b/a.go")
	moved.git("commit", "-q", "-m", "move")
	moved.git("checkout", "-q", "main")
	moved.write(files{apiFile: "#"})
	moved.git("commit", "-q", "-a", "-m", "main goes on")
	moved.git("checkout", "-q", "-")

	got := lintpackages.Select(t.Context(), moved.dir, "main", io.Discard)
	if got != "only:a,b" {
		t.Errorf("a moved file gives %q", got)
	}
}

func TestSelectUnreadable(t *testing.T) {
	t.Parallel()

	folder := newRepo(t, base()).dir

	for name, test := range map[string]struct{ dir, ref string }{
		"no such base":          {folder, "nothing"},
		"no repository":         {t.TempDir(), head},
		"an option as a base":   {folder, "--all"},
		"no base from a caller": {folder, ""},
	} {
		var log strings.Builder

		got := lintpackages.Select(t.Context(), test.dir, test.ref, &log)
		if got != all || !strings.Contains(log.String(), "checking every package: ") {
			t.Errorf("%s: got %q, and the log says %q", name, got, log.String())
		}
	}
}

// The linters look at a type where it's used, too.
func TestSelectUsers(t *testing.T) {
	t.Parallel()

	const dep, depTest, sub = "dep/dep.go", "dep/dep_test.go", "dep/sub/sub.go"

	tree := base()
	maps.Copy(tree, files{
		dep:              "package dep\n\ntype T struct{ A int }\n",
		depTest:          "package dep\n",
		sub:              "package sub\n",
		"far/far.go":     "package far\n\nimport \"example.com/repo/user\"\n",
		"user/user.go":   "package user\n",
		"user/x_test.go": "package user\n\nimport d \"example.com/repo/dep\"\n\nvar x = d.T{A: 1}\n",
	})

	for _, name := range []string{"dep", "dep/sub", "far", "user"} {
		tree[name+"/BUILD.bazel"] = ""
	}

	for name, test := range map[string]selection{
		"a struct with a new field": {
			files{dep: "package dep\n\ntype T struct{ A, B int }\n"}, "only:dep,user",
		},
		"only a test":     {files{depTest: "package dep_test\n"}, "only:dep"},
		"a package below": {files{sub: "package sub\n\nvar X int\n"}, "only:dep/sub"},
	} {
		changed := newRepo(t, tree)
		changed.write(test.change)

		got := lintpackages.Select(t.Context(), changed.dir, head, io.Discard)
		if got != test.want {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}
