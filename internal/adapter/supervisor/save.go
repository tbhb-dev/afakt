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

const (
	clockSkew = time.Second
	clockAge  = 2 * time.Second
)

var errUnsaved = errors.New("the guest answered without a saved workspace")

type clockCorrection struct {
	wall, mono time.Time
	pending    bool
	refused    bool
}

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

// Watch logs when the guest stops or resumes answering, and corrects its clock
// after a host clock jump. It returns when ctx or the session ends.
//
// A silent guest can answer all queued checks at once when it comes back.
// Each check without an answer makes the next wait a quarter longer, which
// reduces unnecessary checks and the backlog after silence: even a year takes
// fewer than 100 checks.
func (g *Guest) Watch(ctx context.Context, every time.Duration, log io.Writer) {
	wait := every
	clock := clockCorrection{
		wall: g.syncedWall, mono: g.syncedMono, pending: false, refused: false,
	}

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

		if !answered {
			wait += wait / 4 //nolint:mnd // see above

			continue
		}

		wait = every

		if g.correctClock(ctx, log, &clock) {
			return
		}
	}
}

// correctClock considers one correction after a health answer and reports if
// the watch ended during the call.
func (g *Guest) correctClock(ctx context.Context, log io.Writer, clock *clockCorrection) bool {
	wall, mono := g.clock()
	if !clock.pending && (wall.Sub(clock.wall)-mono.Sub(clock.mono)).Abs() < clockSkew {
		return false
	}

	err := g.setClock(ctx, wall)
	if ctx.Err() != nil || errors.Is(err, guestconn.ErrSessionEnded) {
		return true
	}

	clock.pending = err != nil || !g.freshClock(wall, mono)
	if !clock.pending {
		clock.wall, clock.mono, clock.refused = wall, mono, false

		return false
	}

	answer, refused := errors.AsType[*guestconn.GuestError](err)
	if refused && !clock.refused && clockRefused(err, answer) {
		clock.refused = true
		_, _ = fmt.Fprintf(log, "the guest refused its clock: %s\n", answer.Data.Reason)
	}

	return false
}

// clockRefused reports whether a guest error refuses the time rather than
// reporting a timeout or full call slots.
func clockRefused(err error, answer *guestconn.GuestError) bool {
	return !late(err) && answer.Code != guestv1.ErrorCodeResourceExhausted
}

// freshClock measures from before the call acquired a slot. The guest applies
// the sampled timestamp, so even a successful answer can leave it behind.
func (g *Guest) freshClock(wall, mono time.Time) bool {
	nowWall, nowMono := g.clock()
	wallElapsed, monoElapsed := nowWall.Sub(wall), nowMono.Sub(mono)

	return monoElapsed < clockAge && wallElapsed.Abs() < clockAge &&
		(wallElapsed-monoElapsed).Abs() < clockSkew
}

// check asks once for the guest's health. It reports whether the guest answered,
// if only with an error, and whether ctx or the session is over.
func (g *Guest) check(ctx context.Context) (bool, bool) {
	//nolint:exhaustruct_v5 // no _meta
	err := g.control.Call(ctx, "health", guestv1.HealthParams{}, nil)
	_, refused := errors.AsType[*guestconn.GuestError](err)

	return err == nil || refused, ctx.Err() != nil || errors.Is(err, guestconn.ErrSessionEnded)
}
