// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

// takesTerm sends to a guest that takes a signal once its main process has started,
// which ends the process.
func takesTerm(t *testing.T, starts <-chan time.Time, report func(int)) sendFunc {
	t.Helper()

	return func(signal string, deadline time.Time) bool {
		select {
		case <-starts:
			if signal != signalTerminate {
				t.Errorf("signal %s", signal)
			}

			report(0)

			return true
		case <-time.After(time.Until(deadline)):
			return false
		}
	}
}

// A command that goes before its main process starts leaves nothing to start. If it
// goes later, the process gets its signal once it runs, and a start that hangs ends
// with the machine. Only --rm forces the machine to end before the start.
func TestAbandonedRun(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		starts  time.Duration // Zero is before the command goes.
		early   bool          // The command goes before it could start anything.
		stopped time.Duration // When the machine ends.
	}{
		"before the start":     {starts: 0, early: true, stopped: 0},
		"during a slow start":  {starts: disconnectGrace / 2, early: false, stopped: disconnectGrace / 2},
		"after the start":      {starts: 0, early: false, stopped: 0},
		"during a stuck start": {starts: never, early: false, stopped: disconnectGrace + killLimit},
	} {
		for _, remove := range []bool{true, false} {
			t.Run(fmt.Sprint(name, ", --rm ", remove), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					life, lifeEnd := io.Pipe()
					stopping, exit, over := newHalt(), newMainExit(), make(chan struct{})
					attached := attachClient(life, Client{Remove: remove}, stopping)
					started := !test.early && attached.start()
					began := time.Now()

					go func() { _ = exit.keep(over) }()
					go stopAfterExit(exit.tried, over, attached.gone, stopping.stop)

					go attached.abandon(
						signalTerminate,
						takesTerm(t, time.After(test.starts), exit.report),
						exit.ended,
					)

					_ = lifeEnd.Close()

					took := awaitTestStop(stopping.stopped, began, never)

					close(over)

					synctest.Wait()

					if took != test.stopped || started == test.early || attached.start() ||
						(stopping.forced.Err() != nil) != (remove && test.early) {
						t.Fatalf("stopped after %v, want %v, started %v, forced %v",
							took, test.stopped, started, stopping.forced.Err())
					}

					time.Sleep(never) // Whatever still waits has given up by then.
				})
			})
		}
	}
}

func awaitTestStop(ctx context.Context, began time.Time, limit time.Duration) time.Duration {
	select {
	case <-ctx.Done():
	case <-time.After(limit):
	}

	return time.Since(began)
}

// silentGuest notes a signal, and never answers.
type silentGuest struct {
	standIn

	sent chan guestv1.SignalParams
}

func (g silentGuest) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	g.sent <- params

	<-ctx.Done()

	return guestv1.SignalResult{}, errors.Join(ctx.Err())
}

// A signal goes to the main process's container, and has a time limit.
func TestSender(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		guest := silentGuest{guestThat(saves), make(chan guestv1.SignalParams, 1)}
		began := time.Now()
		taken := sender(guest)(signalKill, began.Add(killLimit))
		params := <-guest.sent

		if taken || time.Since(began) != killLimit || !isMainKill(params) {
			t.Fatalf("taken %v after %v: %+v", taken, time.Since(began), params)
		}
	})
}

// failingDisk is a disk that fails the step of this record.
func failingDisk(record string, step atomicfile.Step) *faulty {
	disk := new(faulty)
	disk.record, disk.step = record, step
	disk.broken.Store(true)

	return disk
}

// Liveness: a start time that can't be written is written once there's space
// again, or at the last try when the machine ends.
func TestKeepStart(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		spaceAfter, endsAfter time.Duration
		written               bool
	}{
		"room again":       {3 * followDelay, time.Minute, true},
		"space at the end": {time.Minute, time.Minute, true},
		"no space":         {time.Hour, time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				provider := managedProvider(t)
				dir := managedFolder(t, provider, profileOwner)

				rec := recorderOf(dir)

				disk := failingDisk(startedRecord, atomicfile.Write)
				rec.writer = disk.writer()
				_ = rec.mark()

				over, done := make(chan struct{}), make(chan error, 1)

				go func() { done <- rec.keepStart(over) }()

				rec.ranNow()
				synctest.Wait() // The first try has failed.

				time.AfterFunc(test.spaceAfter, func() { disk.broken.Store(false) })
				time.Sleep(test.endsAfter)
				synctest.Wait()
				close(over)

				err := <-done
				if onlyInstance(t, provider).StartedAt.IsZero() == test.written ||
					errors.Is(err, errFull) == test.written {
					t.Errorf("written: %t, %v", !test.written, err)
				}
			})
		})
	}
}

// Without a start, there's no start time to keep.
func TestKeepNoStart(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	rec := recorderOf(dir)

	over := make(chan struct{})
	close(over)

	err := rec.keepStart(over)
	if err != nil || !onlyInstance(t, provider).StartedAt.IsZero() {
		t.Error("a start time without a start")
	}
}
