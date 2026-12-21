// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
)

const exampleID = "example"

type localWorkloads struct {
	id   string
	args []string
}

func (local *localWorkloads) Create(context.Context) (string, error) {
	local.id = exampleID

	return local.id, nil
}

func (local *localWorkloads) Exec(
	_ context.Context, id string, args []string, stdout, stderr io.Writer,
) (int, error) {
	local.id, local.args = id, args

	_, _ = fmt.Fprintln(stdout, "output")
	_, _ = fmt.Fprintln(stderr, "diagnostic")

	return 7, nil
}

func (local *localWorkloads) Delete(_ context.Context, id string) error {
	local.id = id

	return nil
}

func TestLocalWorkloads(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args, command          []string
		id, output, diagnostic string
		code                   int
	}{
		{
			args:       []string{"create"},
			code:       1,
			diagnostic: "error: usage: --local is required\n",
		},
		{
			args:   []string{"create", "--local"},
			id:     exampleID,
			output: exampleID + "\n",
		},
		{
			args:       []string{"exec", "--local", exampleID, "--", "uname", "-a", "__complete"},
			command:    []string{"uname", "-a", "__complete"},
			id:         exampleID,
			code:       7,
			output:     "output\n",
			diagnostic: "diagnostic\n",
		},
		{
			args: []string{"delete", "--local", exampleID},
			id:   exampleID,
		},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			t.Parallel()

			var local localWorkloads

			var stdout, stderr strings.Builder

			var deps factory.Factory

			deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr
			args := append([]string{"workload"}, test.args...)
			code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)
			if code != test.code || local.id != test.id || !slices.Equal(local.args, test.command) ||
				stdout.String() != test.output ||
				stderr.String() != test.diagnostic {
				t.Fatalf("status %d, ID %q, args %v, stdout %q, stderr %q",
					code, local.id, local.args, stdout.String(), stderr.String())
			}
		})
	}
}
