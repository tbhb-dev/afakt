// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/prsize"
)

// askLimit is how long GitHub has for its answer.
const askLimit = 30 * time.Second

// testsQuery lists the tests that depend on the changed packages, without the
// manual ones, and every domain test that depends on them. The universe of the
// search is the tests, and it must not be //...: Bazel then loads what every
// target needs, and downloads gigabytes of tools for every platform.
const testsQuery = "let changed = kind('go_library|go_binary|go_test', set(%s)) in " +
	"let tests = kind('^go_test rule$', //...) " +
	`except attr(tags, '(^\[|, )manual(, |\]$)', //...) in ` +
	"(rdeps($tests, $changed) intersect $tests) " +
	"+ kind('.*_test rule', rdeps(//internal/domain:all, $changed))"

// profileOf names a test's profile, below Bazel's execution root. A test with a
// setting of its own, such as cgo, has another folder than the rest. A test that
// can't run on this system has no executable, and gives an empty line. A test
// with shards has its profiles elsewhere, which profiles names.
const profileOf = "(lambda name, run: run.root.path.removesuffix('bin') + 'testlogs/' + " +
	"name.package + '/' + name.name + '/test.outputs/go.cover' if run else '')" +
	"(target.label, target.files_to_run and target.files_to_run.executable)"

// needsPostgres finds the lines of a profile that no test here ran, in the two
// packages whose tests CI runs again with Postgres.
var needsPostgres = regexp.MustCompile(
	`(?m)^(\S+/internal/(?:adapter/outbound/store/postgres|bootstrap/server)/\S+ \d+) 0$`,
)

// testEvent finds a test's label, or its summary's status, in Bazel's events as
// text. A string there, such as a test's log, has no line breaks to match.
var testEvent = regexp.MustCompile(`(?m)^ *(?:label: "(.*)"|overall_status: (\w+))$`)

var errEdits = errors.New("the checks also saw edits that aren't in the push")

var errNoAnswer = errors.New("GitHub gave no answer")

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
	lint           Lint
	run            Exec
	runTests       Tests
	stderr         io.Writer
	hook           bool
	getenv         func(string) string
	cover          []string // --config=cover, or nothing.
	files          []string // The changed Go files.
	report         report
}

// read runs a program and returns what it prints.
func (c *checker) read(ctx context.Context, name string, args ...string) (string, error) {
	var out strings.Builder

	err := c.run(ctx, &out, c.stderr, name, args...)

	return strings.TrimSpace(out.String()), err
}

// bazel runs a check with bazelisk run. Its output is for people. Every call of Bazel
// gets the same configuration, because Bazel drops its analysis when that changes.
func (c *checker) bazel(ctx context.Context, args ...string) error {
	return c.run(ctx, c.stderr, c.stderr, "bazelisk",
		slices.Concat([]string{"run"}, c.cover, args)...)
}

// test runs bazelisk test, and returns the lines that name the tests that didn't pass.
func (c *checker) test(ctx context.Context, args ...string) (string, error) {
	events, err := c.runTests(ctx, c.stderr, slices.Concat(c.cover, args)...)

	return unpassed(events), err
}

// unpassed names each test with a summary other than a pass.
func unpassed(events string) string {
	var out strings.Builder

	label, slow := "", ""

	for _, found := range testEvent.FindAllStringSubmatch(events, -1) {
		switch status := found[2]; status {
		case "": // A summary's status follows its own label.
			label = found[1]
		case "PASSED", "FLAKY":
		case "TIMEOUT":
			out.WriteString(label + " ran out of time\n")

			slow = "The computer may be busy, so you can run the same command again.\n"
		default:
			out.WriteString(label + " " +
				strings.ToLower(strings.ReplaceAll(status, "_", " ")) + "\n")
		}
	}

	return out.String() + slow
}

// skip reports a push that the hook can't check, because the checks see only the
// files that are checked out. prek sets both variables.
func (c *checker) skip(ctx context.Context) (bool, error) {
	if !c.hook {
		return false, nil
	}

	pushed := c.getenv("PRE_COMMIT_TO_REF")

	switch {
	case strings.HasPrefix(c.getenv("PRE_COMMIT_REMOTE_BRANCH"), "refs/tags/"):
		_, err := io.WriteString(c.stderr, "skipped, because this pushes a tag\n")

		return true, err
	case pushed == "":
		return false, nil
	}

	commits, err := c.read(ctx, "git", "rev-parse", pushed+"^{commit}", "HEAD")

	want, head, _ := strings.Cut(commits, "\n")
	if err != nil || want == head {
		return false, err
	}

	_, err = io.WriteString(c.stderr, "skipped, because this doesn't push what's checked out\n")

	return true, err
}

// check runs every check, and goes on after one that fails.
func (c *checker) check(ctx context.Context, ref string) error {
	skipped, err := c.skip(ctx)
	if err != nil || skipped {
		return err
	}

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

		var out strings.Builder

		err = c.measure(ctx, &out, base, c.checkTests(ctx, packages))
		c.report.add("coverage", out.String(), err)
	}

	// golangci_lint_test includes the formatters, but the hook leaves it out.
	if len(c.files) > 0 {
		format := []string{"@afakt_rules_go//private:golangci_fmt_tool", "--", "fmt", "--diff"}
		c.report.add("Go formatting", "", c.bazel(ctx, slices.Concat(format, c.files)...))
	}

	named, err := c.checkLint(ctx, base)
	c.report.add("linters and formatting", named, err)

	if !c.hook {
		exceptions := []string{"@afakt_rules//lint:lint_baselines", "--", base, "HEAD"}
		c.report.add("linter exceptions", "", c.bazel(ctx, exceptions...))
	}

	c.checkDocs(ctx, base)
	c.checkBuildFiles(ctx)

	if c.hook && !c.report.Passed {
		c.reportEdits(ctx)
	}

	return ctx.Err()
}

// checkDocs checks the knowledge base if the branch changes a page or its schema.
// The second test finds invalid MDX and inline exceptions without a reason.
func (c *checker) checkDocs(ctx context.Context, base string) {
	docs := []string{"diff", "--name-only", base, "--", "docs/src/content/docs", "docs/cue"}

	pages, err := c.read(ctx, "git", docs...)
	if err != nil || pages != "" {
		named, testErr := c.test(ctx, "//docs:kb_check_test", "//docs:records_test")
		c.report.add("knowledge base", named, errors.Join(err, testErr))
	}
}

func (c *checker) checkBuildFiles(ctx context.Context) {
	err := c.bazel(ctx, "//:gazelle_go", "--", "-mode=diff")
	if err != nil {
		err = fmt.Errorf("bazelisk run //:gazelle_go updates them: %w", err)
	}

	c.report.add("BUILD files", "", err)
	c.report.add("JS BUILD files", "", c.bazel(ctx, "//:gazelle.check"))
}

// reportEdits names the edits that the checks saw and the push doesn't have.
func (c *checker) reportEdits(ctx context.Context) {
	edits, err := c.read(ctx, "git", "diff", "--name-only", "HEAD")
	if err != nil || edits != "" {
		c.report.add("no other edits", "Commit or stash these files, and push again:\n"+edits+"\n",
			errors.Join(err, errEdits))
	}
}

func (c *checker) checkSize(ctx context.Context, base string) {
	var out strings.Builder

	err := c.size(ctx, &out, c.getenv, base, "HEAD")
	if errors.Is(err, prsize.ErrOverLimit) && c.getenv(prsize.ExemptVariable) == "" {
		patterns, askErr := c.askGitHub(ctx)
		if askErr != nil {
			out.WriteString(prsize.ExemptVariable + " isn't set, and " + askErr.Error() + "\n")
		} else {
			out.Reset()

			err = c.size(ctx, &out, func(name string) string {
				if name == prsize.ExemptVariable {
					return patterns
				}

				return c.getenv(name)
			}, base, "HEAD")
		}
	}

	if err != nil {
		out.WriteString("for a stacked pull request, set AFAKT_PR_BASE to the branch below it\n")
	}

	c.report.add("size", out.String(), err)
}

// askGitHub reads the repository's Actions variable that CI passes to the size check.
// It names the repository, because origin can be a local copy.
func (c *checker) askGitHub(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()

	var out, stderr strings.Builder

	err := c.run(ctx, &out, &stderr, "gh", "variable", "get", prsize.ExemptVariable,
		"--repo", "tbhb-dev/afakt")
	if err == nil {
		return strings.TrimSpace(out.String()), nil
	}

	reason, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
	if ctx.Err() != nil {
		reason = "it took over " + askLimit.String()
	}

	return "", fmt.Errorf("%w: %s", errNoAnswer, cmp.Or(reason, err.Error()))
}

// checkLint runs the fault handling, architecture and format tests. Outside the hook,
// it also runs the Go linter and the checks of prose.
func (c *checker) checkLint(ctx context.Context, base string) (string, error) {
	args := []string{
		"--keep_going", "--skip_incompatible_explicit_targets",
		"//:fault_handling_test", "//:go_arch_lint_test", "//:format_test",
	}

	if !c.hook {
		args = append(args, "--repo_env=AFAKT_LINT_PACKAGES="+c.lint(ctx, base),
			"//:golangci_lint_test",
			"//:vale_test", "//:rumdl_test", "//:markdown_wrap_test", "//:cspell_test")
	}

	return c.test(ctx, args...)
}

// packages lists the Bazel packages that hold a changed Go file, and keeps the
// path of each file that still exists.
func (c *checker) packages(ctx context.Context, base string) ([]string, error) {
	out, err := c.read(ctx, "git", "diff", "-z", "--name-only", "--no-renames", base, "--",
		"*.go", ":(exclude)vendor/", ":(exclude)rules/")

	var found []string

	for name := range strings.SplitSeq(out, "\x00") {
		dir := path.Dir(name)

		_, missing := os.Stat(filepath.Join(dir, "BUILD.bazel"))
		if name != "" && missing == nil {
			found = append(found, "/"+path.Join("/", dir)+":all")
		}

		// bazelisk run changes the folder, so the path is absolute.
		full, _ := filepath.Abs(name)

		_, missing = os.Stat(full)
		if name != "" && missing == nil {
			c.files = append(c.files, full)
		}
	}

	return slices.Compact(slices.Sorted(slices.Values(found))), err
}

// checkTests runs the tests that depend on the packages, and returns them.
func (c *checker) checkTests(ctx context.Context, packages []string) []string {
	out, err := c.read(ctx, "bazelisk", "query",
		fmt.Sprintf(testsQuery, strings.Join(packages, " ")))
	tests := strings.Fields(out)
	named := ""

	if err == nil && len(tests) > 0 {
		named, err = c.test(ctx, append([]string{
			"--keep_going", "--skip_incompatible_explicit_targets", "--",
		}, tests...)...)
	}

	c.report.add("tests", named, err)

	return tests
}

// measure joins the profiles of these tests for the coverage command. Earlier
// runs leave profiles of other tests in the folder, so it reads no other.
func (c *checker) measure(ctx context.Context, out io.Writer, base string, tests []string) error {
	root, err := c.read(ctx, "bazelisk", "info", "--config=cover", "execution_root")
	if err != nil {
		return err
	}

	names, err := c.read(ctx, "bazelisk", "cquery", "--config=cover", "--output=starlark",
		"--starlark:expr="+profileOf, "set("+strings.Join(tests, " ")+")")
	if err != nil {
		return err
	}

	shards, err := c.shardCounts(ctx, tests)
	if err != nil {
		return err
	}

	profile, err := os.CreateTemp("", "go.cover-*")
	if err != nil {
		return fmt.Errorf("create profile: %w", err)
	}

	defer func() { _ = errors.Join(profile.Close(), os.Remove(profile.Name())) }()

	for _, name := range profiles(strings.Fields(names), shards) {
		content, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // Bazel named both.
		if err == nil {
			_, err = profile.Write(needsPostgres.ReplaceAll(content, []byte("$1 1")))
		}

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("join the profile %s: %w", name, err)
		}
	}

	return c.coverage(ctx, out, c.getenv, base, profile.Name())
}

// shardCounts has the shard count of each test, by its folder below testlogs.
// Bazel gives -1 for a test that doesn't set one.
func (c *checker) shardCounts(ctx context.Context, tests []string) (map[string]int, error) {
	out, err := c.read(ctx, "bazelisk", "query", "--output=streamed_jsonproto",
		"--proto:output_rule_attrs=shard_count", "set("+strings.Join(tests, " ")+")")
	if err != nil {
		return nil, err
	}

	counts := map[string]int{}

	for decoder := json.NewDecoder(strings.NewReader(out)); ; {
		var target struct {
			Rule struct {
				Name      string `json:"name"`
				Attribute []struct {
					Name     string `json:"name"`
					IntValue int    `json:"intValue"`
				} `json:"attribute"`
			} `json:"rule"`
		}

		err = decoder.Decode(&target)
		if errors.Is(err, io.EOF) {
			return counts, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the shard counts: %w", err)
		}

		folder := strings.Replace(strings.TrimPrefix(target.Rule.Name, "//"), ":", "/", 1)

		for _, attribute := range target.Rule.Attribute {
			if attribute.Name == "shard_count" {
				counts[folder] = attribute.IntValue
			}
		}
	}
}

// profiles replaces the profile of each test that has shards with one for each
// shard. It goes by the test's shard count, because folders that an earlier
// count left over stay in testlogs.
func profiles(names []string, shards map[string]int) []string {
	const own = "/test.outputs/go.cover"

	var found []string

	for _, name := range names {
		folder := strings.TrimSuffix(name, own)
		_, test, _ := strings.Cut(folder, "testlogs/")

		count := shards[test]
		if count <= 1 { // Bazel makes no folder for a single shard.
			found = append(found, name)

			continue
		}

		for shard := range count {
			found = append(found,
				fmt.Sprintf("%s/shard_%d_of_%d%s", folder, shard+1, count, own))
		}
	}

	return found
}
