// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package list_test

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type one struct{ factory.LocalWorkloads }

func (one) List(context.Context) ([]workload.Local, error) {
	var item workload.Local

	code := 7
	item.ID, item.Image = "an-id-that-stays-whole", "registry.example/a/long/image:tag"
	item.State, item.ExitCode = workload.LocalExited, &code

	return []workload.Local{item}, nil
}

// A terminal that's too narrow cuts the image name, and nothing else.
func TestRunCutsOnlyTheImage(t *testing.T) {
	t.Parallel()

	var out, errs strings.Builder

	var opts list.Options

	opts.Limit, opts.Out, opts.Errors = 1, &out, &errs
	opts.Output.Width = 40

	err := list.Run(t.Context(), one{LocalWorkloads: nil}, opts)

	want := "an-id-that-stays-whole  exited  7     regis...  "
	if err != nil || !strings.Contains(out.String(), want) {
		t.Fatalf("narrow table: %q, %v", out.String(), err)
	}
}
