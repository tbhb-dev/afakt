// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/check"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errFake = errors.New("fake failure")

// The names of the fake parts, and the Go files that most cases change.
const sizePart, coveragePart = "size-part", "coverage-part"

const hookFlag = "--hook"

// What both ways of running the linters start with.
const lintTests = "--keep_going --skip_incompatible_explicit_targets " +
	"//:fault_handling_test //:go_arch_lint_test //:format_test"

// What only the full check runs.
const (
	slowTests = "//:golangci_lint_test " +
		"//:vale_test //:rumdl_test //:markdown_wrap_test //:cspell_test\n"
	exceptions = "@afakt_rules//lint:lint_baselines -- base HEAD\n"
)

const goFile = "p/p.go\x00p/deleted.go\x00"

// summary is what Bazel 9.3 writes about one test, cut down.
func summary(label, status string) string {
	return "event {\nid {\n  test_summary {\n    label: \"" + label + "\"\n  }\n}\n" +
		"test_summary {\n  total_run_count: 1\n  overall_status: " + status + "\n}\n}\n"
}

// A test's log is in the events too, and a build error has a label and no summary.
const otherEvents = `progress {
  stderr: "    a_test.go:5: overall_status: TIMEOUT\n"
}
id {
  target_completed {
    label: "//p:broken_test"
  }
}
`

type scenario struct {
	diff, fail, format  string   // The changed Go files, what fails, and the output mode.
	pages               string   // The changed docs pages.
	events              string   // What Bazel writes about the tests that fail.
	args, want, without []string // The arguments, and what the log does and doesn't hold.
	commits             string   // The pushed commit and HEAD.
	stderr              io.Writer
	log                 *bytes.Buffer
}

// call logs a program or a part that ran.
func (s scenario) call(line string) error {
	// A test call's events go to a file, whose random name the log leaves out.
	before, flag, asked := strings.Cut(line, "--build_event_text_file=")
	if asked {
		file, rest, _ := strings.Cut(flag, " ")
		line = before + rest

		if strings.Contains(line, s.fail) {
			err := os.WriteFile(file, []byte(s.events), 0o600)
			if err != nil {
				return fmt.Errorf("write events: %w", err)
			}
		}
	}

	s.log.WriteString(line + "\n")

	if s.fail != "" && strings.Contains(line, s.fail) {
		return errFake
	}

	return nil
}

func (s scenario) exec(_ context.Context, stdout, _ io.Writer, name string, args ...string) error {
	line := name + " " + strings.Join(args, " ")

	for prefix, answer := range map[string]string{
		"git merge-base": "base\n", "git rev-parse": s.commits,
		"git diff -z": s.diff, "git diff --name-only HEAD": s.diff, "git diff --name-only base": s.pages,
		"bazelisk query": "//p:p_test\n//q:q_test\n", "bazelisk info": "root\n",
		// Bazel's answer for q's test, which can't run here, is an empty line.
		"bazelisk cquery": "out-ST-1/p.cover\n\nout/none.cover\n",
	} {
		if strings.HasPrefix(line, prefix) {
			_, _ = io.WriteString(stdout, answer)
		}
	}

	return s.call(line)
}

// part logs its arguments, and what p's test wrote if one names that profile.
func (s scenario) part(name string) check.Part {
	return func(_ context.Context, _ io.Writer, args ...string) error {
		for _, arg := range args {
			content, _ := os.ReadFile(arg) //nolint:gosec // The test's own file.
			s.log.Write(content)
		}

		return s.call(name + " " + strings.Join(args, " "))
	}
}

// run returns every program and part that ran, then the report.
func run(t *testing.T, test scenario) (string, error) {
	t.Helper()

	test.log = new(bytes.Buffer)
	mode := func() (cmdutil.OutputMode, error) {
		return cmdutil.OutputMode{Format: test.format, Agent: false}, nil
	}
	//nolint:exhaustruct_v5 // The command reads these alone.
	deps := factory.Factory{
		Stdout: test.log,
		Stderr: cmp.Or(test.stderr, io.Discard),
		Getenv: os.Getenv,
	}
	lint := func(_ context.Context, base string) string { return "only:p-since-" + base }
	cmd := check.NewCmdCheck(
		deps,
		mode,
		test.part(sizePart),
		test.part(coveragePart),
		lint,
		test.exec,
	)
	cmd.SetArgs(test.args)
	err := cmd.ExecuteContext(t.Context())

	return test.log.String(), err
}

// workspace changes to a folder with a Go package and the coverage profile of its test.
func workspace(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())

	for name, content := range map[string]string{
		"p/BUILD.bazel": "", "p/p.go": "",
		"root/out-ST-1/p.cover": "m/internal/bootstrap/server/a.go:1.1,2.2 1 0\n" +
			"m/internal/bootstrap/a.go:1.1,2.2 1 0\n",
	} {
		err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o750),
			os.WriteFile(name, []byte(content), 0o600))
		if err != nil {
			t.Fatal(err)
		}
	}
}

//nolint:paralleltest,exhaustruct_v5 // Chdir sets the folder, and a case names what it changes.
func TestCheck(t *testing.T) {
	workspace(t)

	for name, test := range map[string]scenario{
		"no Go files": {
			args: []string{hookFlag}, format: cmdutil.ModeJSON,
			want: []string{
				"git merge-base origin/main HEAD", "size-part base HEAD", "bazelisk run //:gazelle.check",
				"bazelisk test " + lintTests + "\n", `"base":"base","passed":true`,
			},
			without: []string{"query", "--config=cover", coveragePart, "golangci", "kb_check_test", exceptions},
		},
		"wrong knowledge base": {
			pages: "docs/src/content/docs/a.md\n", fail: "records_test", args: []string{hookFlag},
			events: summary("//docs:kb_check_test", "TIMEOUT"),
			want: []string{
				"//docs:kb_check_test //docs:records_test\n", "PASS JS",
				"FAIL knowledge base\n//docs:kb_check_test ran out of time\nThe computer may be busy",
			},
		},
		"a Go change": {
			diff: goFile, args: []string{"--base", "topic"},
			want: []string{
				"git merge-base topic HEAD", "set(//p:all)", "/test.outputs/go.cover", "set(//p:p_test //q:q_test)\n",
				"--skip_incompatible_explicit_targets -- //p:p_test //q:q_test",
				lintTests + " --repo_env=AFAKT_LINT_PACKAGES=only:p-since-base " + slowTests,
				exceptions, "bazelisk run --config=cover //:gazelle_go -- -mode=diff",
				"server/a.go:1.1,2.2 1 1\nm/internal/bootstrap/a.go:1.1,2.2 1 0\ncoverage-part base ",
				"fmt --diff /", "/p/p.go\n", "PASS coverage\n",
			},
			without: []string{"deleted.go", "testdata", "knowledge base"},
		},
		"too large":         {fail: sizePart, want: []string{"FAIL size\n", "set AFAKT_PR_BASE"}},
		"stale BUILD files": {fail: "gazelle_go", want: []string{"FAIL BUILD files\n", "PASS JS"}},
		"a wrong word":      {fail: "cspell", want: []string{"FAIL linters and formatting\n", "PASS BUILD files\n"}},
		"a new exception":   {fail: "baselines", want: []string{"FAIL linter exceptions\n", "PASS BUILD files\n"}},
		"unformatted Go": {
			diff: goFile, args: []string{hookFlag}, fail: "golangci_fmt_tool",
			want: []string{"FAIL Go formatting\n", "FAIL no other edits\n", "push again:\np/p.go"},
		},
	} {
		t.Run(name, test.verify)
	}
}

// verify runs the command, and looks for what the case wants and doesn't.
func (s scenario) verify(t *testing.T) {
	t.Helper()

	got, err := run(t, s)

	if (err != nil) != (s.fail != "") {
		t.Errorf("unexpected error result: %v", err)
	}

	for _, text := range slices.Concat(s.want, s.without) {
		if strings.Contains(got, text) != slices.Contains(s.want, text) {
			t.Errorf("%q is missing or unwanted in:\n%s", text, got)
		}
	}
}

func TestNamesTests(t *testing.T) {
	t.Chdir(t.TempDir())

	err := errors.Join(os.Mkdir("p", 0o750), os.WriteFile("p/BUILD.bazel", nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	// Without subtests, because t.Chdir rules out t.Parallel.
	for _, test := range []struct {
		fail, events, want string
		without            []string
	}{
		{ // Tests that didn't pass.
			"-- //p:p_test",
			summary("//p:slow_test", "TIMEOUT") + otherEvents +
				summary("//p:bad_test", "FAILED") + summary("//p:good_test", "PASSED") +
				summary("//p:flaky_test", "FLAKY"),
			"FAIL tests\n//p:slow_test ran out of time\n//p:bad_test failed\n" +
				"The computer may be busy, so you can run the same command again.\nerror: fake failure\n",
			[]string{"good_test", "flaky_test", "broken_test"},
		},
		{ // A build error.
			"-- //p:p_test", otherEvents, "FAIL tests\nerror: fake failure\n",
			[]string{"broken_test", "busy"},
		},
		{ // A lint test failed.
			"format_test", summary("//:format_test", "FAILED"),
			"FAIL linters and formatting\n//:format_test failed\nerror: ",
			[]string{"busy"},
		},
	} {
		var named scenario

		named.diff, named.args = goFile, []string{hookFlag}
		named.fail, named.events = test.fail, test.events
		named.want, named.without = []string{test.want}, test.without
		named.verify(t)
	}
}

// With //... as its universe, the query downloads tools for every platform.
func TestTestsQuery(t *testing.T) {
	t.Chdir(t.TempDir())

	err := errors.Join(os.Mkdir("p", 0o750), os.WriteFile("p/BUILD.bazel", nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	var test scenario

	test.diff = goFile

	got, err := run(t, test)
	if err != nil {
		t.Fatal(err)
	}

	_, query, _ := strings.Cut(got, "bazelisk query ")
	query, _, _ = strings.Cut(query, "\n")

	if strings.Contains(query, "rdeps(//...") {
		t.Errorf("the universe of the query is every target:\n%s", query)
	}

	// Without the anchors, Bazel also finds go_nogo_test, which builds every package.
	for _, part := range []string{
		"kind('^go_test rule$', //...)",
		`except attr(tags, '(^\[|, )manual(, |\]$)', //...)`,
		"+ kind('.*_test rule', rdeps(//internal/domain:all, $changed))",
	} {
		if !strings.Contains(query, part) {
			t.Errorf("%q is missing in the query:\n%s", part, query)
		}
	}
}

// The checks see only the files that are checked out, so the hook skips other pushes.
func TestHookSkips(t *testing.T) {
	for name, test := range map[string]struct {
		branch, commits, want string
		skipped               bool
	}{
		"a tag":               {"refs/tags/v1", "a\na", "pushes a tag", true},
		"another commit":      {"refs/heads/b", "a\nb", "what's checked out", true},
		"what's checked out":  {"refs/heads/b", "a\na", "", false},
		"without a push (CI)": {"", "", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PRE_COMMIT_REMOTE_BRANCH", test.branch)
			t.Setenv("PRE_COMMIT_TO_REF", strings.TrimPrefix(test.branch, "refs/heads/"))

			var log bytes.Buffer

			//nolint:exhaustruct_v5 // The case names what it changes.
			got, err := run(t, scenario{
				args: []string{hookFlag}, commits: test.commits, stderr: &log,
			})
			if err != nil {
				t.Fatal(err)
			}

			if strings.Contains(got, "PASS size") == test.skipped ||
				!strings.Contains(log.String(), test.want) {
				t.Errorf("skipped is not %t:\n%s%s", test.skipped, got, log.String())
			}
		})
	}
}
