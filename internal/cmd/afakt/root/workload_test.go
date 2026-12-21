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

type localWorkloads struct {
	id   string
	args []string
}

func (local *localWorkloads) Create(context.Context) (string, error) {
	local.id = "example"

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

	var local localWorkloads

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr

	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		return root.Execute(t.Context(), root.NewCmdRoot(deps), append([]string{"workload"}, args...))
	}

	if run("create") != 1 || local.id != "" || !strings.Contains(stderr.String(), "--local is required") {
		t.Fatalf("missing flag: %q", stderr.String())
	}

	if run("create", "--local") != 0 || stdout.String() != "example\n" || stderr.Len() != 0 {
		t.Fatalf("create: %q, %q", stdout.String(), stderr.String())
	}

	if run("exec", "--local", "example", "--", "uname", "-a", "__complete") != 7 ||
		local.id != "example" || !slices.Equal(local.args, []string{"uname", "-a", "__complete"}) ||
		stdout.String() != "output\n" || stderr.String() != "diagnostic\n" {
		t.Fatalf("exec: %v, %q, %q", local.args, stdout.String(), stderr.String())
	}

	if run("delete", "--local", "example") != 0 || local.id != "example" || stderr.Len() != 0 {
		t.Fatalf("delete: %q", stderr.String())
	}
}
