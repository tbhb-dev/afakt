// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pr_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/adapters/devtool"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/check"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/size"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/prsize"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func git(t *testing.T, args string) {
	t.Helper()

	var out bytes.Buffer

	args = "-c user.name=t -c user.email=t@example.org -c commit.gpgsign=false " + args

	err := devtool.Run(t.Context(), &out, &out, "git", strings.Fields(args)...)
	if err != nil {
		t.Fatalf("git: %v: %s", err, &out)
	}
}

// group builds the commands with fakes for everything that check runs.
func group(out io.Writer, mode func() (cli.OutputMode, error)) pr.Options {
	getenv := func(string) string { return "" }
	answers := map[string]string{
		"git merge-base": "HEAD~1", "git diff -z": "p/p.go\x00", "bazelisk query": "//p:p_test",
	}

	return pr.Options{
		Size: size.Options{
			Stdout: out,
			Getenv: getenv,
			Mode:   mode,
			Measure: func(context.Context, string, string, string, []string) (prsize.Size, int, error) {
				return prsize.Size{Code: 1, Raw: 2}, 0, nil
			},
		},
		Coverage: coverage.Options{Stdout: out, Mode: mode},
		Check: check.Options{
			Size:     nil, // The group gives check its parts.
			Coverage: nil,
			Stdout:   out,
			Stderr:   io.Discard,
			Getenv:   getenv,
			Mode:     mode,
			Lint:     func(context.Context, string) string { return "only:" },
			Run: func(_ context.Context, stdout, _ io.Writer, name string, args ...string) error {
				line := name + " " + strings.Join(args, " ")
				for prefix, answer := range answers {
					if strings.HasPrefix(line, prefix) {
						_, _ = io.WriteString(stdout, answer)
					}
				}

				return nil
			},
			RunTests: func(context.Context, io.Writer, ...string) (string, error) { return "", nil },
		},
	}
}

// The report of check is JSON here, and its parts still write plain text into it.
func TestCheckRunsItsParts(t *testing.T) {
	t.Chdir(t.TempDir())
	git(t, "init -q")
	git(t, "commit -q --allow-empty -m base")

	err := errors.Join(os.Mkdir("p", 0o750), os.WriteFile("p/BUILD.bazel", nil, 0o600),
		os.WriteFile("p/p.go", []byte("package p\n\nfunc F() {\n\t_ = 1\n}\n"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	git(t, "add -A")
	git(t, "commit -q -m change")

	var out bytes.Buffer

	cmd := pr.NewCmdPR(group(&out, func() (cli.OutputMode, error) {
		return cli.OutputMode{Format: cli.ModeJSON, Agent: false}, nil
	}))
	cmd.SetArgs([]string{"check", "--hook"})

	err = cmd.ExecuteContext(t.Context())
	if err != nil {
		t.Fatalf("%v: %s", err, &out)
	}

	for _, want := range []string{
		`"output":"code 1 of 400 lines\nraw  2 of 1500 lines\n"`,
		`"output":"coverage 0 of 1 lines (0%)\nuncovered p/p.go:4-4\n"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q is missing in %s", want, &out)
		}
	}
}

func TestOutputFlagsThatDisagree(t *testing.T) {
	t.Parallel()

	for _, args := range []string{"size a b", "coverage profile", "check"} {
		var out bytes.Buffer

		cmd := pr.NewCmdPR(group(&out, func() (cli.OutputMode, error) {
			return cli.OutputMode{Format: "", Agent: false}, errors.ErrUnsupported
		}))
		cmd.SetArgs(strings.Fields(args))
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)

		err := cmd.ExecuteContext(t.Context())
		if _, usage := errors.AsType[*cli.FlagError](err); !usage || out.Len() > 0 {
			t.Errorf("%s: %v, output %q", args, err, &out)
		}
	}
}
