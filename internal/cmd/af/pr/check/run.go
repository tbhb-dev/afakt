// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// testsQuery lists the tests that depend on the changed packages, without the
// manual ones, and every domain test that depends on them.
const testsQuery = "let changed = kind('go_library|go_binary|go_test', set(%s)) in " +
	"(kind('go_test rule', rdeps(//..., $changed)) " +
	`except attr(tags, '(^\[|, )manual(, |\]$)', //...)) ` +
	"+ kind('.*_test rule', rdeps(//internal/domain:all, $changed))"

// CI runs the tests of these packages again, with Postgres.
const store, server = "//internal/adapter/outbound/store/postgres:all",
	"//internal/bootstrap/server:all"

type result struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Output string `json:"output"`
}

//nolint:tagliatelle // The keys are spelled as af pr size spells its own.
type report struct {
	Schema string   `json:"schema_version"`
	Base   string   `json:"base"`
	Passed bool     `json:"passed"`
	Checks []result `json:"checks"`
}

func (r *report) add(name, output string, err error) {
	if err != nil {
		output += "error: " + err.Error() + "\n"
		r.Passed = false
	}

	r.Checks = append(r.Checks, result{Name: name, Passed: err == nil, Output: output})
}

// text is the report for people.
func (r *report) text() string {
	var out strings.Builder

	for _, got := range r.Checks {
		verdict := map[bool]string{true: "PASS ", false: "FAIL "}[got.Passed]
		out.WriteString(verdict + got.Name + "\n" + got.Output)
	}

	return out.String()
}

// checker runs the checks in the current folder.
type checker struct {
	size, coverage Part
	run            Exec
	stderr         io.Writer
	hook           bool
	cover          []string // --config=cover, or nothing.
	report         report
}

// read runs a program and returns what it prints.
func (c *checker) read(ctx context.Context, name string, args ...string) (string, error) {
	var out strings.Builder

	err := c.run(ctx, &out, c.stderr, name, args...)

	return strings.TrimSpace(out.String()), err
}

// bazel runs a Bazel check, whose output is for people. Every call gets the same
// configuration, because Bazel drops its analysis when that changes.
func (c *checker) bazel(ctx context.Context, verb string, args ...string) error {
	return c.run(ctx, c.stderr, c.stderr, "bazelisk",
		slices.Concat([]string{verb}, c.cover, args)...)
}

// check runs every check, and goes on after one that fails.
func (c *checker) check(ctx context.Context, ref string) error {
	base, err := c.read(ctx, "git", "merge-base", ref, "HEAD")
	if err != nil {
		return fmt.Errorf("no merge base with %q, so name another with --base: %w", ref, err)
	}

	c.report.Base = base
	c.checkSize(ctx, base)

	packages, err := c.packages(ctx, base)
	if err != nil {
		return err
	}

	if len(packages) > 0 {
		c.cover = []string{"--config=cover"}
		c.checkCoverage(ctx, base, packages, c.checkTests(ctx, packages))
	}

	c.report.add("linters and formatting", "", c.checkLint(ctx, base))
	c.report.add("BUILD files", "", c.bazel(ctx, "run", "//:gazelle_go", "--", "-mode=diff"))
	c.report.add("JS BUILD files", "", c.bazel(ctx, "run", "//:gazelle.check"))

	return ctx.Err() //nolint:wrapcheck // Exit reads the cancellation as it is.
}

func (c *checker) checkSize(ctx context.Context, base string) {
	var out strings.Builder

	err := c.size(ctx, &out, base, "HEAD")
	if err != nil {
		out.WriteString("for a stacked pull request, set AFAKT_PR_BASE to the branch below it\n")
	}

	c.report.add("size", out.String(), err)
}

// checkLint runs the architecture and format tests, and the two Go linters
// outside the hook.
func (c *checker) checkLint(ctx context.Context, base string) error {
	args := []string{"--keep_going", "//:go_arch_lint_test", "//:format_test"}

	if !c.hook {
		packages, err := c.read(ctx, "bash", ".github/lint-packages.sh", base)
		if err != nil {
			return err
		}

		args = append(args, "--repo_env=AFAKT_LINT_PACKAGES="+packages,
			"//:golangci_lint_test", "//:go_fix_test")
	}

	return c.bazel(ctx, "test", args...)
}

// packages lists the Bazel packages that hold a changed Go file.
func (c *checker) packages(ctx context.Context, base string) ([]string, error) {
	out, err := c.read(ctx, "git", "diff", "--name-only", "--no-renames", base, "--",
		"*.go", ":(exclude)vendor/", ":(exclude)rules/")
	if err != nil {
		return nil, err
	}

	var found []string

	for name := range strings.Lines(out) {
		dir := path.Dir(name) // The newline is in the last element.

		_, err = os.Stat(filepath.Join(dir, "BUILD.bazel"))
		if err == nil {
			found = append(found, "/"+path.Join("/", dir)+":all")
		}
	}

	return slices.Compact(slices.Sorted(slices.Values(found))), nil
}

// checkTests runs the tests that depend on the packages, and returns them.
func (c *checker) checkTests(ctx context.Context, packages []string) []string {
	out, err := c.read(ctx, "bazelisk", "query",
		fmt.Sprintf(testsQuery, strings.Join(packages, " ")))
	tests := strings.Fields(out)

	if err == nil && len(tests) > 0 {
		err = c.bazel(ctx, "test", append([]string{
			"--keep_going", "--skip_incompatible_explicit_targets", "--",
		}, tests...)...)
	}

	c.report.add("tests", "", err)

	return tests
}

func (c *checker) checkCoverage(ctx context.Context, base string, packages, tests []string) {
	var out strings.Builder

	err := c.measure(ctx, &out, base, tests)
	if err != nil && (slices.Contains(packages, store) || slices.Contains(packages, server)) {
		out.WriteString("error: " + err.Error() +
			"\nnot a failure here, because CI also runs the Postgres tests\n")

		err = nil
	}

	c.report.add("coverage", out.String(), err)
}

// measure joins the profiles of these tests for the coverage command. Earlier
// runs leave profiles of other tests in the folder, so it reads no other.
func (c *checker) measure(ctx context.Context, out io.Writer, base string, tests []string) error {
	logs, err := c.read(ctx, "bazelisk", "info", "--config=cover", "bazel-testlogs")
	if err != nil {
		return err
	}

	profile, err := os.CreateTemp("", "go.cover-*")
	if err != nil {
		return fmt.Errorf("create profile: %w", err)
	}

	defer func() { _ = errors.Join(profile.Close(), os.Remove(profile.Name())) }()

	for _, test := range tests {
		name := filepath.Join(logs, strings.Replace(test, ":", "/", 1), "test.outputs", "go.cover")

		content, err := os.ReadFile(name) //nolint:gosec // Bazel named the folder and the test.
		if err == nil {
			_, err = profile.Write(content)
		}

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("join the profile of %s: %w", test, err)
		}
	}

	return c.coverage(ctx, out, base, profile.Name())
}
