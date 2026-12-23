// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package coverage_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prcoverage"
)

func TestThreshold(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args              []string
		covered, runnable int
		fails             bool
	}{
		{[]string{"a", "b", "c"}, 0, 9, false},
		{[]string{"a", "b", "c"}, 7, 10, true},
		{[]string{"a", "b", "c"}, 8, 10, false},
		{[]string{"--all", "b", "c"}, 0, 100, false},
		{[]string{"a", "b"}, 1, 1, true},
	} {
		var out bytes.Buffer

		cmd := coverage.NewCmdCoverage(factory.Factory{Stdout: &out},
			func() (cmdutil.OutputMode, error) { return cmdutil.OutputMode{}, nil },
			func(context.Context, string, string, string, []string) (prcoverage.Report, error) {
				return prcoverage.Report{
					Covered: test.covered, Runnable: test.runnable,
					Uncovered: []prcoverage.Block{{"x.go", 1, 2}},
				}, nil
			})
		cmd.SetArgs(test.args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true

		err := cmd.ExecuteContext(t.Context())
		if (err != nil) != test.fails {
			t.Errorf("%v %d/%d: %v", test.args, test.covered, test.runnable, err)
		}

		if test.runnable == 10 && !strings.Contains(out.String(), "uncovered x.go:1-2") {
			t.Errorf("output %q", out.String())
		}
	}
}

func TestJSON(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"a", "b", "c"}, {"--all", "b", "c"}} {
		var out bytes.Buffer

		cmd := coverage.NewCmdCoverage(factory.Factory{Stdout: &out},
			func() (cmdutil.OutputMode, error) { return cmdutil.OutputMode{Format: cmdutil.ModeJSON}, nil },
			func(context.Context, string, string, string, []string) (prcoverage.Report, error) {
				return prcoverage.Report{
					Covered: 1, Runnable: 2,
					Uncovered: []prcoverage.Block{{"x.go", 1, 2}},
					Skipped:   []prcoverage.Skipped{{"y.go", "why"}},
					Packages:  []prcoverage.Package{{"full", 2, 2}, {"weak", 0, 2}},
				}, nil
			})
		cmd.SetArgs(args)

		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got := out.String(); !strings.Contains(got, `"runnable_lines":2`) {
			t.Errorf("output %q", got)
		}
	}
}
