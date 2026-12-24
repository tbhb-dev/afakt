// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package view_test

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type lost struct{ factory.LocalWorkloads }

func (lost) View(context.Context, string) (workload.LocalView, error) {
	var found workload.LocalView

	found.State = workload.LocalLost

	return found, nil
}

// A main process that ended without a saved status has an unknown one.
func TestRunShowsUnknownStatus(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	var opts view.Options

	opts.Out = &out

	err := view.Run(t.Context(), lost{LocalWorkloads: nil}, opts)
	if err != nil || !strings.Contains(out.String(), "its main process has ended") ||
		!strings.Contains(out.String(), "Exit status: unknown\n") {
		t.Fatalf("view: %q, %v", out.String(), err)
	}
}
