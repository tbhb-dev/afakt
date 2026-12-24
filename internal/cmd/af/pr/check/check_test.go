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

// The changed Go file of most cases, one in a package that needs Postgres, and
// the names of the fake parts.
const sizePart, coveragePart = "size-part", "coverage-part"

const goFile, postgresFile = "p/p.go\n", "internal/adapter/outbound/store/postgres/p.go\n"

type scenario struct {
	diff, fail, format  string   // What Git names, what fails, and the output mode.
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
		"git merge-base": "base\n", "git diff": s.diff, "bash ": "only:p\n",
		"bazelisk query": "//p:p_test\n//q:q_test\n", "bazelisk info": "logs\n",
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
		"p/BUILD.bazel": "", "internal/adapter/outbound/store/postgres/BUILD.bazel": "",
		"logs/p/p_test/test.outputs/go.cover": "profile of p\n",
	} {
		err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o750),
			os.WriteFile(name, []byte(content), 0o600))
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, test := range map[string]scenario{
		"docs only": {
			args: []string{"--hook"}, format: cmdutil.ModeJSON,
			want: []string{
				"git merge-base origin/main HEAD", "size-part base HEAD",
				"bazelisk test --keep_going //:go_arch_lint_test //:format_test\n",
				"bazelisk run //:gazelle.check", `"base":"base","passed":true`,
			},
			without: []string{"query", "--config=cover", coveragePart, "golangci"},
		},
		"a Go change": {
			diff: goFile, args: []string{"--base", "topic"},
			want: []string{
				"git merge-base topic HEAD", "set(//p:all)",
				"--skip_incompatible_explicit_targets -- //p:p_test //q:q_test",
				"--repo_env=AFAKT_LINT_PACKAGES=only:p //:golangci_lint_test //:go_fix_test",
				"bazelisk run --config=cover //:gazelle_go -- -mode=diff",
				"profile of p\ncoverage-part base ", "PASS coverage\n",
			},
		},
		"too little coverage": {diff: goFile, fail: coveragePart, want: []string{"FAIL coverage\n"}},
		"too large":           {fail: sizePart, want: []string{"FAIL size\n", "set AFAKT_PR_BASE"}},
		"stale BUILD files":   {fail: "gazelle_go", want: []string{"FAIL BUILD files\n", "PASS JS"}},
		"too little coverage beside Postgres": {
			diff: postgresFile, fail: coveragePart,
			want: []string{"PASS coverage\n", "CI also runs the Postgres tests"},
		},
		"no base": {fail: "merge-base", without: []string{sizePart}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := run(t, test)

			if (err != nil) != (test.fail != "" && test.diff != postgresFile) {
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
