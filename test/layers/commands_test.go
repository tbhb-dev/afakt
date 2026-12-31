// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package layers_test

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// go-cli-013: a command's package has its folder's name without hyphens. What
// commands may print or call is in forbidigo's settings, in .golangci.yml.
func TestCommandPackages(t *testing.T) {
	t.Parallel()

	checked, problems, err := commandPackages(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	if checked == 0 {
		t.Fatal("missing the sources of commands below " + modules)
	}

	for _, problem := range problems {
		t.Error(problem)
	}
}

func TestCommandPackagesPlanted(t *testing.T) {
	t.Parallel()

	const folder = modules + "area/internal/cli/af/kb/generate-id/"

	_, problems, err := commandPackages(fstest.MapFS{
		folder + "good.go":      goFile("package generateid"),
		folder + "good_test.go": goFile("package generateid_test"),
		folder + "bad.go":       goFile("package id"),
	})

	want := []string{folder + "bad.go: package id, want generateid"}
	if err != nil || !slices.Equal(problems, want) {
		t.Fatalf("%q, %v, want %q", problems, err, want)
	}
}

// commandPackages counts the Go files of the modules' commands, and names each one whose
// package doesn't have the name of its folder.
func commandPackages(repository fs.FS) (int, []string, error) {
	names, err := goFiles(repository)
	if err != nil {
		return 0, nil, err
	}

	var (
		checked  int
		problems []string
	)

	for _, name := range names {
		if !strings.HasPrefix(name, modules) || !strings.Contains(name, "/internal/cli/") {
			continue
		}

		file, err := parse(repository, name)
		if err != nil {
			return 0, nil, err
		}

		checked++

		want := strings.ReplaceAll(path.Base(path.Dir(name)), "-", "")
		got := file.code.Name.Name

		// External tests use Go's _test suffix.
		if strings.HasSuffix(name, "_test.go") {
			got = strings.TrimSuffix(got, "_test")
		}

		if got != want {
			problems = append(problems, name+": package "+got+", want "+want)
		}
	}

	return checked, problems, nil
}
