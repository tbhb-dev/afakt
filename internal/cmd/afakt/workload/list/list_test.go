// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package list_test

import (
	"context"
	"strings"
	"testing"
	"time"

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

type lost struct{ factory.LocalWorkloads }

func (lost) List(context.Context) ([]workload.Local, error) {
	code := 7

	return []workload.Local{
		{ID: "a", State: workload.LocalLost, ExitCode: nil, Image: "", CreatedAt: time.Now()},
		{ID: "b", State: workload.LocalLost, ExitCode: &code, Image: "", CreatedAt: time.Now()},
		{ID: "c", State: workload.LocalRunning, ExitCode: nil, Image: "", CreatedAt: time.Now()},
	}, nil
}

// The main process of a lost workload has ended, with or without a known status.
func TestRunShowsUnknownStatus(t *testing.T) {
	t.Parallel()

	var out, errs strings.Builder

	var opts list.Options

	opts.Limit, opts.Out, opts.Errors = 3, &out, &errs

	err := list.Run(t.Context(), lost{LocalWorkloads: nil}, opts)

	for _, want := range []string{"a   lost     unknown", "b   lost     7  ", "c   running  -  "} {
		if err != nil || !strings.Contains(out.String(), want) {
			t.Errorf("table without %q: %q, %v", want, out.String(), err)
		}
	}
}
