// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package export_test

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/export"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

type missing struct{ error }

func (missing) Hint() string { return "git fetch" }

func TestExport(t *testing.T) {
	t.Parallel()

	const (
		args, asJSON, ran = "a:b c:d", "--json a:b c:d", ".HEAD[a:b c:d]"
		warning           = "warning: no file has tag:\\x1b\n"
		refused           = `"code":"usage","exit_code":1,"hint":"export --help","message":`
	)

	var found kbquery.Export

	found.Unmatched, found.Pages = []string{"tag:\x1b"}, make([]kbquery.Page, 1)
	found.Pages[0].Body = strings.Repeat("x", 20000)

	for _, row := range []struct {
		args, ran string
		err       error
		out       io.Writer
		want      string // In standard error.
	}{
		{asJSON, ran, nil, nil, warning},
		{"--at v1 " + asJSON, ".v1[a:b c:d]", nil, nil, warning},
		{"--json --at=", "", nil, nil, refused + `"--at requires a commit"`},
		{args, "", nil, nil, "error: usage: an export is always JSON, so use --json\n"},
		{"--plain --json", "", nil, nil, "must agree"},
		{asJSON, ran, &kbquery.UsageError{Message: "no such filter"}, nil, refused + `"no such filter"`},
		{asJSON, ran, missing{os.ErrNotExist}, nil, `"exit_code":1,"hint":"git fetch","message":"export pages: `},
		{asJSON, ran, nil, (*os.File)(nil), `"message":"write export: write JSON: invalid argument"`},
	} {
		got, stdout, stderr, status := execute(t, strings.Fields(row.args), found, row.err, row.out)
		// The output is larger than the limit of other commands, and isn't cut.
		whole := strings.Contains(stdout, found.Pages[0].Body)

		success := row.want == warning
		if got != row.ran || !strings.Contains(stderr, row.want) || whole != success ||
			(status == 0) != success || (stdout != "") != success {
			t.Errorf("%q: ran %s, status %d, %q, %.300s", row.args, got, status, stderr, stdout)
		}
	}
}

// execute runs af export, and says what it gave the runner.
func execute(
	t *testing.T, args []string, found kbquery.Export, failure error, out io.Writer,
) (string, string, string, int) {
	t.Helper()

	var results, diagnostics bytes.Buffer

	ran := ""

	getenv := func(string) string { return "" }
	run := func(_ context.Context, dir, rev string, filters []string) (kbquery.Export, error) {
		ran = fmt.Sprint(dir, rev, filters)

		return found, failure
	}

	var flags *cli.OutputFlags

	mode := func() (cli.OutputMode, error) { return flags.Mode(getenv, false) }
	cmd := export.NewCmdExport(export.Options{
		Stdout: cmp.Or(out, io.Writer(&results)), Stderr: &diagnostics,
		Getenv: getenv, Mode: mode, Run: run,
	})
	flags = cli.RegisterOutputFlags(cmd, "AFAKT_")
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(t.Context())
	output, _ := mode()
	status := cli.Exit(err, &diagnostics, output)

	return ran, results.String(), diagnostics.String(), status
}
