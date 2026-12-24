// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"context"
	"errors"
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

const goFile = "p/p.go\x00p/deleted.go\x00"

type scenario struct {
	diff, fail, format  string   // The changed Go files, what fails, and the output mode.
	pages               string   // The changed docs pages.
	args, want, without []string // The arguments, and what the log does and doesn't hold.
	log                 *bytes.Buffer
}

// call logs a program or a part that ran.
func (s scenario) call(line string) error {
	s.log.WriteString(line + "\n")

	if s.fail != "" && strings.Contains(line, s.fail) {
		return errFake
	}

	return nil
}

func (s scenario) exec(_ context.Context, stdout, _ io.Writer, name string, args ...string) error {
	line := name + " " + strings.Join(args, " ")

	for prefix, answer := range map[string]string{
		"git merge-base": "base\n", "git diff -z": s.diff, "bash ": "only:p\n",
		"git diff --name-only": s.pages,
		"bazelisk query":       "//p:p_test\n//q:q_test\n", "bazelisk info": "logs\n",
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
	deps := factory.Factory{Stdout: test.log, Stderr: io.Discard, Getenv: os.Getenv}
	cmd := check.NewCmdCheck(deps, mode, test.part(sizePart), test.part(coveragePart), test.exec)
	cmd.SetArgs(test.args)
	err := cmd.ExecuteContext(t.Context())

	return test.log.String(), err
}

//nolint:paralleltest,exhaustruct_v5 // Chdir sets the folder, and a case names what it changes.
func TestCheck(t *testing.T) {
	t.Chdir(t.TempDir())

	for name, content := range map[string]string{
		"p/BUILD.bazel": "", "p/p.go": "",
		"logs/p/p_test/test.outputs/go.cover": "m/internal/bootstrap/server/a.go:1.1,2.2 1 0\n" +
			"m/internal/bootstrap/a.go:1.1,2.2 1 0\n",
	} {
		err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o750),
			os.WriteFile(name, []byte(content), 0o600))
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, test := range map[string]scenario{
		"no Go files": {
			args: []string{hookFlag}, format: cmdutil.ModeJSON,
			want: []string{
				"git merge-base origin/main HEAD", "size-part base HEAD", "bazelisk run //:gazelle.check",
				"bazelisk test --keep_going //:go_arch_lint_test //:format_test\n", `"base":"base","passed":true`,
			},
			without: []string{"query", "--config=cover", coveragePart, "golangci", "cue_test"},
		},
		"wrong front matter": {
			pages: "docs/src/content/docs/a.md\n", fail: "cue_test", args: []string{hookFlag},
			want: []string{"bazelisk test //docs:cue_test\n", "FAIL front matter\n", "PASS JS"},
		},
		"a Go change": {
			diff: goFile, args: []string{"--base", "topic"},
			want: []string{
				"git merge-base topic HEAD", "set(//p:all)",
				"--skip_incompatible_explicit_targets -- //p:p_test //q:q_test",
				"--repo_env=AFAKT_LINT_PACKAGES=only:p //:golangci_lint_test //:go_fix_test",
				"bazelisk run --config=cover //:gazelle_go -- -mode=diff",
				"server/a.go:1.1,2.2 1 1\nm/internal/bootstrap/a.go:1.1,2.2 1 0\ncoverage-part base ",
				"fmt --diff /", "/p/p.go\n", "PASS coverage\n",
			},
			without: []string{"deleted.go", "testdata", "front matter"},
		},
		"too large":         {fail: sizePart, want: []string{"FAIL size\n", "set AFAKT_PR_BASE"}},
		"stale BUILD files": {fail: "gazelle_go", want: []string{"FAIL BUILD files\n", "PASS JS"}},
		"unformatted Go": {
			diff: goFile, args: []string{hookFlag},
			fail: "golangci_fmt_tool", want: []string{"FAIL Go formatting\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := run(t, test)

			if (err != nil) != (test.fail != "") {
				t.Errorf("unexpected error result: %v", err)
			}

			for _, text := range slices.Concat(test.want, test.without) {
				if strings.Contains(got, text) != slices.Contains(test.want, text) {
					t.Errorf("%q is missing or unwanted in:\n%s", text, got)
				}
			}
		})
	}
}
