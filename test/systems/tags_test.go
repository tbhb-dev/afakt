// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package systems_test

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const tags = `the tags are "ci-macos" and "ci-windows"`

// A test asks CI to run it on another system with one of these tags. CI picks the
// tests by the whole tag, so a misspelled one runs nothing there, without a word.
//
//nolint:gochecknoglobals // Go has no constant patterns.
var (
	starlarkComment = regexp.MustCompile(`(?m)#.*$`)
	// A quoted word, not a file or a label.
	ciWord = regexp.MustCompile(`["']ci-[^"'./:]*["']`)
)

// tagFaults returns what's wrong with the tags of each BUILD and .bzl file.
func tagFaults(repository fs.FS) ([]string, error) {
	var found []string

	err := fs.WalkDir(repository, ".", func(name string, entry fs.DirEntry, err error) error {
		switch base := path.Base(name); {
		case err != nil:
			return err
		case entry.IsDir() && name != "." && skipped.MatchString(name):
			return fs.SkipDir
		case entry.IsDir() || base != "BUILD" && base != "BUILD.bazel" && path.Ext(base) != ".bzl":
			return nil
		}

		data, err := fs.ReadFile(repository, name)
		for _, fault := range targetFaults(string(data)) {
			found = append(found, name+": "+fault)
		}

		return err //nolint:wrapcheck // It names the file.
	})

	return found, err //nolint:wrapcheck // Each error names its file.
}

// targetFaults reads one file, a target at a time: each ends with a ) of its own.
func targetFaults(text string) []string {
	var found []string

	for target := range strings.SplitSeq(starlarkComment.ReplaceAllString(text, ""), "\n)\n") {
		for _, word := range ciWord.FindAllString(target, -1) {
			switch tag := strings.Trim(word, `"'`); {
			case tag != "ci-macos" && tag != "ci-windows":
				found = append(found, word+" is no tag that CI knows: "+tags+
					". Each word that starts with ci- counts as a tag")
			case strings.Contains(target, `"manual"`):
				found = append(found, word+` is on a target that's "manual" too, which CI's //... `+
					`leaves out: take one of them off. To run on another system, `+tags)
			}
		}
	}

	return found
}

func TestSystemTags(t *testing.T) {
	t.Parallel()

	// Bazel puts the repository's files two folders up.
	repository := os.DirFS("../..")

	// A test that reads nothing passes, so look for a file that has to be there.
	_, err := fs.Stat(repository, "cmd/afakt/BUILD.bazel")
	if err != nil {
		t.Fatalf("the test's data is missing: %v", err)
	}

	found, err := tagFaults(repository)
	if err != nil {
		t.Fatal(err)
	}

	for _, fault := range found {
		t.Error(fault)
	}
}

// TestTagMistakes plants the mistakes that the check is for.
func TestTagMistakes(t *testing.T) {
	t.Parallel()

	const rule = "go_test(\n    name = \"a_test\",\n    tags = %,\n)\n"

	for name, mistake := range map[string]struct {
		file, tags string
		want       string // A part of the one fault, or nothing.
	}{
		"both tags":            {"p/BUILD.bazel", `["ci-macos", "ci-windows"]`, ""},
		"a misspelled tag":     {"p/BUILD.bazel", `["ci-windws"]`, `"ci-windws" is no tag`},
		"a longer tag":         {"p/BUILD", `["ci-windows-arm64"]`, "is no tag"},
		"a tag in a macro":     {"p/defs.bzl", `['ci-linux']`, "is no tag"},
		"manual beside a tag":  {"p/BUILD.bazel", "[\n        \"ci-macos\",\n        \"manual\",\n    ]", `"manual" too`},
		"manual added to tags": {"p/BUILD.bazel", `["manual"] + ["ci-windows"]`, `"manual" too`},
		"a comment":            {"p/BUILD.bazel", `[]  # "ci-only" and "manual"`, ""},
		"a file's name":        {"p/BUILD.bazel", `["ci-run.sh", "//:ci-x"]`, ""},
		"a module's own rules": {"rules/p/BUILD.bazel", `["ci-only"]`, ""},
	} {
		// The target before it is manual, and that's its own matter.
		text := strings.Replace(rule, "%", `["manual"]`, 1) + strings.Replace(rule, "%", mistake.tags, 1)

		found, err := tagFaults(plant(map[string]string{mistake.file: text}))
		if err != nil {
			t.Fatal(err)
		}

		right := len(found) == 0
		if mistake.want != "" {
			right = !right && !slices.ContainsFunc(found, func(fault string) bool {
				return !strings.Contains(fault, mistake.want)
			})
		}

		if !right {
			t.Errorf("%s: found %q, want %q", name, found, mistake.want)
		}
	}
}
