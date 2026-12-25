// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

// SaveLimit is the longest that a save may take.
const SaveLimit = 10 * time.Second

// graceMs is how long the guest's processes have between TERM and KILL.
const graceMs = 500

var errUnsaved = errors.New("the guest answered without a saved workspace")

// Save has the guest end everything and save its disks, and then closes the
// session, which makes the guest power itself off. Each error means that nobody
// knows whether the workspace is saved, and leaves the session open.
func (g *Guest) Save(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, SaveLimit)
	defer cancel()

	var result guestv1.ShutdownResult

	//nolint:exhaustruct_v5 // no _meta
	params := guestv1.ShutdownParams{GraceMs: new(graceMs)}

	err := g.control.Call(ctx, "shutdown", params, &result)
	if err != nil {
		return fmt.Errorf("the save isn't confirmed: %w", err)
	}

	if !slices.Contains(result.Saved, guestv1.SavedDiskWorkspace) {
		return errUnsaved
	}

	g.Close()

	return nil
}

// Watch logs once when the guest stops answering, and once when it answers
// again. It returns when ctx or the session ends.
//
// A silent guest can answer all checks at once when it comes back, and too many
// late answers end its session. So each check without an answer makes the next
// wait a quarter longer, and even a year of silence takes fewer than 100 checks.
func (g *Guest) Watch(ctx context.Context, every time.Duration, log io.Writer) {
	wait := every

	for silent := false; ; {
		select {
		case <-ctx.Done():
			return
		case <-g.control.Done():
			return
		case <-time.After(wait):
		}

		answered, over := g.check(ctx)
		if over {
			return
		}

		if answered == silent {
			silent = !answered

			line := "the guest answers again"
			if silent {
				line = "the guest doesn't answer: the workload keeps running"
			}

			_, _ = fmt.Fprintln(log, line)
		}

		wait += wait / 4 //nolint:mnd // see above
		if answered {
			wait = every
		}
	}
}

// check asks once for the guest's health. It reports whether the guest answered,
// if only with an error, and whether ctx or the session is over.
func (g *Guest) check(ctx context.Context) (bool, bool) {
	//nolint:exhaustruct_v5 // no _meta
	err := g.control.Call(ctx, "health", guestv1.HealthParams{}, nil)
	_, refused := errors.AsType[*guestconn.GuestError](err)

	return err == nil || refused, ctx.Err() != nil || errors.Is(err, guestconn.ErrSessionEnded)
}
