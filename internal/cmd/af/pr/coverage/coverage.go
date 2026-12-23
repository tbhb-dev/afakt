// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package coverage defines the af pr coverage command.
package coverage

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prcoverage"
)

const (
	percent  = 80
	smallest = 10 // Fewer lines that can run are too noisy to judge.
	weakest  = 10
)

var errUncovered = errors.New("tests run too few of the changed lines, so test the listed ones")

// NewCmdCoverage constructs the coverage command.
func NewCmdCoverage(
	deps factory.Factory,
	mode func() (cmdutil.OutputMode, error),
	measure func(ctx context.Context, dir, base, head string, profiles []string) (prcoverage.Report, error),
) *cobra.Command {
	cmd := new(cobra.Command)

	var all bool

	cmd.Use, cmd.Short = "coverage BASE HEAD PROFILES...", "Check that tests run the changed Go lines"
	cmd.Long = fmt.Sprintf(`Check that tests run the changed Go lines.

Read each go.cover file under the PROFILES directories, such as the one that
bazel info bazel-testlogs prints, after bazel test --config=cover. Fail when they ran under %d%% of the lines that
HEAD changed since it left BASE and that can run. Fewer than %d such lines pass.

Test files, test data, generated files, and vendored files don't count. Neither
do paths with -pr-coverage in the .gitattributes file at BASE. The command lists
what else it leaves out: package main, files that this system doesn't build, and
packages that have a //coverage:vm-only comment with a reason.

With --all, take HEAD and PROFILES alone, print the total and the %d weakest
packages, and don't fail for low coverage.`, percent, smallest, weakest)
	cmd.Flags().BoolVar(&all, "all", false, "measure every Go file at HEAD")
	cmd.Args = cmdutil.WrapArgs(cobra.MinimumNArgs(2)) //nolint:mnd // HEAD and PROFILES.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		base := ""
		if !all {
			if err = cobra.MinimumNArgs(3)(command, args); err != nil { //nolint:mnd // BASE too.
				return cmdutil.FlagErrorFunc(command, err)
			}

			base, args = args[0], args[1:]
		}

		got, err := measure(command.Context(), ".", base, args[0], args[1:])
		if err != nil {
			return err
		}

		return report(deps.Stdout, got, output.Format, all)
	}

	return cmd
}

func report(out io.Writer, got prcoverage.Report, format string, all bool) error {
	if all {
		slices.SortFunc(got.Packages, func(a, b prcoverage.Package) int {
			// Compare the shares without division, then the lines missed.
			return cmp.Or(cmp.Compare(a.Covered*b.Runnable, b.Covered*a.Runnable),
				cmp.Compare(b.Runnable-b.Covered, a.Runnable-a.Covered), cmp.Compare(a.Dir, b.Dir))
		})
		got.Packages = slices.DeleteFunc(got.Packages, func(p prcoverage.Package) bool { return p.Runnable == 0 })
		got.Packages = got.Packages[:min(weakest, len(got.Packages))]
	}

	var err error

	if format == cmdutil.ModeJSON {
		err = json.NewEncoder(out).Encode(document(got, all))
	} else {
		_, err = io.WriteString(out, text(got, all))
	}

	if err != nil {
		return fmt.Errorf("write coverage: %w", err)
	}

	if !all && got.Runnable >= smallest && got.Covered*100 < percent*got.Runnable {
		return errUncovered
	}

	return nil
}

func share(covered, runnable int) int {
	if runnable == 0 {
		return 100
	}

	return covered * 100 / runnable
}

func text(got prcoverage.Report, all bool) string {
	var out strings.Builder

	fmt.Fprintf(&out, "coverage %d of %d lines (%d%%)\n",
		got.Covered, got.Runnable, share(got.Covered, got.Runnable))

	if all {
		for _, p := range got.Packages {
			fmt.Fprintf(&out, "%3d%% %d of %d %s\n", share(p.Covered, p.Runnable), p.Covered, p.Runnable, p.Dir)
		}

		return out.String()
	}

	for _, block := range got.Uncovered {
		fmt.Fprintf(&out, "uncovered %s:%d-%d\n", block.File, block.First, block.Last)
	}

	for _, skipped := range got.Skipped {
		fmt.Fprintf(&out, "not counted %s: %s\n", skipped.File, skipped.Reason)
	}

	return out.String()
}

func document(got prcoverage.Report, all bool) map[string]any {
	found := map[string]any{
		"schema_version": "v1", "covered_lines": got.Covered, "runnable_lines": got.Runnable,
	}

	if all {
		packages := []map[string]any{}
		for _, p := range got.Packages {
			packages = append(packages,
				map[string]any{"dir": p.Dir, "covered_lines": p.Covered, "runnable_lines": p.Runnable})
		}

		found["weakest_packages"] = packages

		return found
	}

	uncovered, skipped := []map[string]any{}, []map[string]any{}
	for _, b := range got.Uncovered {
		uncovered = append(uncovered, map[string]any{"file": b.File, "first": b.First, "last": b.Last})
	}

	for _, s := range got.Skipped {
		skipped = append(skipped, map[string]any{"file": s.File, "reason": s.Reason})
	}

	found["uncovered"], found["not_counted"] = uncovered, skipped
	found["percent_needed"], found["smallest_judged"] = percent, smallest

	return found
}
