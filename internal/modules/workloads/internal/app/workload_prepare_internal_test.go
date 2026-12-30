// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: a preparation that's canceled at any of its steps, or finds too little disk
// space, gives an error, and no virtual machine is asked for. The next one then goes
// through.
func TestPrepareStops(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		// 0 cancels before the first step, 1 to 4 in that step, and 5 has a full disk.
		const before, steps, diskFull = 0, 4, 5

		var opts workloads.LocalOptions

		where := rapid.IntRange(before, diskFull).Draw(run, "where")

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		made := newStarter("")
		made.passing = func(string) {
			if len(made.steps) == where {
				cancel()
			}
		}

		switch where {
		case before:
			cancel()
		case diskFull:
			made.free = domain.MinFreeSpace - 1
		}

		service := made.service()
		_, err := service.Create(ctx, opts, []string{startCommand}, nil)

		full := where == diskFull
		if err == nil || errors.Is(err, context.Canceled) == full || len(made.steps) > steps ||
			slices.Contains(made.steps, "launch") {
			run.Fatalf("%d: %v after %v", where, err, made.steps)
		}

		made.free, made.passing = domain.MinFreeSpace, func(string) {}

		_, err = service.Create(t.Context(), opts, []string{startCommand}, nil)
		if err != nil || !slices.Contains(made.steps, "launch") {
			run.Fatalf("after the stop: %v after %v", err, made.steps)
		}
	})
}
