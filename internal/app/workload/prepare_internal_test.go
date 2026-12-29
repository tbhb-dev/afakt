// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const diskFull = "disk-full"

// canceler cancels a start in the middle of one of its steps.
type canceler struct {
	*starter

	at     string
	cancel context.CancelFunc
}

func (c canceler) Free(folder string) (uint64, error) {
	if c.at == "at-free" {
		c.cancel()
	}

	return c.starter.Free(folder)
}

func (c canceler) Resolve(ctx context.Context, image string) (string, error) {
	if c.at == "at-resolve" {
		c.cancel()
	}

	return c.starter.Resolve(ctx, image)
}

//nolint:ireturn // As the interface says.
func (c canceler) Open(ctx context.Context) (Boot, string, error) {
	if c.at == "at-open" {
		c.cancel()
	}

	_, link, err := c.starter.Open(ctx)

	return c, link, errors.Join(err)
}

// Safety: a preparation that's canceled at any point, or finds too little disk space,
// gives an error, and no virtual machine is asked for. The next one then goes through.
func TestPrepareStops(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var opts workload.LocalOptions

		where := rapid.SampledFrom([]string{"before", "at-open", "at-free", "at-resolve", diskFull}).
			Draw(run, "where")
		ctx, cancel := context.WithCancel(t.Context())

		defer cancel()

		made := newStarter("")
		stops := canceler{starter: made, at: where, cancel: cancel}
		service := made.service()
		service.Host, service.DiskSpace = stops, stops

		switch where {
		case "before":
			cancel()
		case diskFull:
			made.free = workload.MinFreeSpace - 1
		}

		_, err := service.Create(ctx, opts, []string{startCommand}, nil)

		full := where == diskFull
		if err == nil || errors.Is(err, context.Canceled) == full ||
			slices.Contains(made.steps, "launch") || slices.Contains(made.steps, "run") {
			run.Fatalf("%s: %v after %v", where, err, made.steps)
		}

		made.free, stops.at = workload.MinFreeSpace, ""
		service.Host, service.DiskSpace = stops, stops

		_, err = service.Create(t.Context(), opts, []string{startCommand}, nil)
		if err != nil || !slices.Contains(made.steps, "launch") {
			run.Fatalf("after %s: %v after %v", where, err, made.steps)
		}
	})
}
