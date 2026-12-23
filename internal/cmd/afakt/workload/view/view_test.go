// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package view_test

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type one struct{ factory.LocalWorkloads }

func (one) View(context.Context, string) (workload.LocalView, error) {
	var item workload.LocalView

	code, given := 7, true
	item.ID, item.State, item.ExitCode = "id", workload.LocalExited, &code
	item.HasCommand, item.Command = &given, []string{"sh", "-c", "token=hunter2\x1b"}
	item.Disks = []workload.LocalDisk{{Name: "work", SizeBytes: 2 << 30, UsedBytes: 1536}}

	return item, nil
}

func TestRunHidesTheCommandUnlessAsked(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		format string
		show   bool
		want   []string
	}{
		{cmdutil.ModePlain, false, []string{
			"Exit status: 7\n", "Command:     hidden", "work       1.5 KiB used of 2.0 GiB\n",
		}},
		{cmdutil.ModePlain, true, []string{`Command:     "sh" "-c" "token=hunter2\x1b"`}},
		{cmdutil.ModeJSON, false, []string{`"exit_code":7,`, `"has_command":true,"disks"`}},
		{cmdutil.ModeJSON, true, []string{`"command":["sh","-c","token=hunter2\u001b"]`}},
	} {
		var out strings.Builder

		var opts view.Options

		opts.ShowCommand, opts.Out, opts.Output.Format = test.show, &out, test.format

		err := view.Run(t.Context(), one{LocalWorkloads: nil}, opts)
		if err != nil || strings.Contains(out.String(), "hunter2") != test.show {
			t.Fatalf("view: %q, %v", out.String(), err)
		}

		for _, want := range test.want {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("view lacks %q: %q", want, out.String())
			}
		}
	}
}
