// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package lintpackages chooses the Bazel packages that the two Go linters check
// for a change.
package lintpackages

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Any of these reasons makes the linters check every package.
var (
	errChanged  = errors.New("every package depends on this file")
	errNoChange = errors.New("no change")
	errName     = errors.New("can't list the package")
)

// linterFiles match the linters' configuration, versions and rules, and this package.
var linterFiles = regexp.MustCompile(
	`^(\.bazelrc|\.bazelversion|rules/preset\.bazelrc|\.golangci\.yml|` +
		`lint\.bzl|files\.bzl|(rules/go|internal/lintpackages|(internal/)?cmd/lint-packages)/.*)$`,
)

// Select returns the value of AFAKT_LINT_PACKAGES for the change from ref to the
// working tree of the Git repository at dir: "only:" and the packages that have a
// changed file or import a changed package or module. It returns "all" when every package depends
// on a changed file, or when it can't read the change, and writes the reason to log.
func Select(ctx context.Context, dir, ref string, log io.Writer) string {
	found, err := packages(ctx, dir, ref)
	if err != nil {
		_, _ = fmt.Fprintf(log, "lint-packages: checking every package: %v\n", err)

		return "all"
	}

	list := strings.Join(slices.Compact(slices.Sorted(slices.Values(found))), ",")
	_, _ = fmt.Fprintf(log, "lint-packages: checking %s\n", list)

	return "only:" + list
}

func packages(ctx context.Context, dir, ref string) ([]string, error) {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}

	base, err := git(ctx, top, "merge-base", ref, "HEAD")
	if err != nil {
		return nil, err
	}

	files, err := changes(ctx, top, base)
	if err != nil {
		return nil, err
	}

	more, err := dependents(ctx, top, base, files)
	if err != nil {
		return nil, err
	}

	var found []string

	for _, file := range append(files, more...) {
		switch {
		case strings.HasPrefix(file, "vendor/"):
		case linterFiles.MatchString(file):
			return nil, fmt.Errorf("%w: %s", errChanged, file)
		case strings.ContainsAny(file, ",\"\n"):
			// Commas separate the packages, and Bazel gets the list as one option.
			return nil, fmt.Errorf("%w of %q", errName, file)
		default:
			found = append(found, packageOf(top, file))
		}
	}

	return found, nil
}

// changes lists the files at top that differ from the commit base.
func changes(ctx context.Context, top, base string) ([]string, error) {
	changed, err := git(ctx, top, "diff", "--name-only", "--no-renames", "-z", base)
	if err != nil {
		return nil, err
	}

	added, err := git(ctx, top, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}

	files := split(changed + added)
	if len(files) == 0 {
		return nil, fmt.Errorf("%w from %s", errNoChange, base)
	}

	return files, nil
}

// packageOf names the Bazel package that has the file. The root's name is empty.
func packageOf(top, file string) string {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		for _, build := range []string{"BUILD.bazel", "BUILD"} {
			info, err := os.Stat(filepath.Join(top, filepath.FromSlash(dir), build))
			if err == nil && !info.IsDir() {
				return dir
			}
		}
	}

	return ""
}

// git returns the output without the newline at its end.
func git(ctx context.Context, dir, verb string, args ...string) (string, error) {
	//nolint:gosec // Each argument reaches Git as it is, without a shell.
	cmd := exec.CommandContext(ctx, "git", append([]string{verb}, args...)...)
	cmd.Dir = dir

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", verb, err)
	}

	return strings.TrimSuffix(string(out), "\n"), nil
}

func split(out string) []string {
	return strings.FieldsFunc(out, func(char rune) bool { return char == 0 })
}
