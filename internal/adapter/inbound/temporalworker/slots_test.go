// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"go.temporal.io/sdk/worker"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
)

const modeCancel, modeFail = "cancel", "fail"

var errSlotStuck = errors.New("slot stuck")

// Safety and liveness: after a used slot is released, ReserveSlot blocks until
// wait succeeds; unused releases never call wait; a live wait failure triggers
// onFatal once without retrying; canceling ctx stops wait without calling onFatal.
func TestWorkerSlotSupplier(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		mode := rapid.SampledFrom([]string{"ok", modeFail, modeCancel}).Draw(trial, "mode")
		unused := rapid.IntRange(0, 3).Draw(trial, "unused")

		synctest.Test(t, func(t *testing.T) { checkSlotSupplier(t, mode, unused) })
	})
}

func newTestSlotSupplier(
	t *testing.T, mode string, fatalCh chan<- error, cancel context.CancelFunc,
) (worker.Options, <-chan struct{}, chan<- struct{}, *int) {
	t.Helper()

	entered, release := make(chan struct{}), make(chan struct{})
	waits := 0

	wait := func(wctx context.Context) error {
		waits++

		close(entered)

		select {
		case <-release:
			if mode == modeFail {
				return errSlotStuck
			}

			return nil
		case <-wctx.Done():
			return errors.Join(wctx.Err())
		}
	}

	opts, err := temporalworker.AgentWorkerOptions(fatalCh, cancel, wait)
	if err != nil {
		t.Fatal(err)
	}

	return opts, entered, release, &waits
}

func checkSlotSupplier(t *testing.T, mode string, unused int) {
	t.Helper()

	fatalCh := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	opts, entered, release, waits := newTestSlotSupplier(t, mode, fatalCh, cancel)
	slot := opts.Tuner.GetActivityTaskSlotSupplier()

	for range unused {
		permit, rerr := slot.ReserveSlot(ctx, nil)
		if rerr != nil || permit == nil {
			t.Fatalf("unused reserve: %v, %v", permit, rerr)
		}

		slot.ReleaseSlot(nil)
	}

	if *waits != 0 {
		t.Fatalf("unused releases waited %d times", *waits)
	}

	permit, err := slot.ReserveSlot(ctx, nil)
	if err != nil || permit == nil || slot.TryReserveSlot(nil) != nil {
		t.Fatalf("first reserve: %v, %v", permit, err)
	}

	slot.MarkSlotUsed(nil)
	slot.ReleaseSlot(nil)

	done := make(chan error, 1)

	go func() {
		_, rerr := slot.ReserveSlot(ctx, nil)
		done <- rerr
	}()

	<-entered
	synctest.Wait()

	if len(done) != 0 {
		t.Fatal("ReserveSlot returned while wait was blocked")
	}

	if mode == modeCancel {
		cancel()
	} else {
		close(release)
	}

	assertSlotOutcome(ctx, t, mode, <-done, *waits, fatalCh, slot)
}

func assertSlotOutcome(
	ctx context.Context, t *testing.T, mode string, rerr error, waits int,
	fatalCh <-chan error, slot worker.SlotSupplier,
) {
	t.Helper()

	wantErr := map[string]error{
		"ok": nil, modeCancel: context.Canceled, modeFail: context.Canceled,
	}[mode]
	if waits != 1 || !errors.Is(rerr, wantErr) || (mode != modeFail && len(fatalCh) != 0) {
		t.Fatalf("%s: waits=%d err=%v fatal=%d", mode, waits, rerr, len(fatalCh))
	}

	if mode == modeFail {
		_, again := slot.ReserveSlot(context.WithoutCancel(ctx), nil)
		if !errors.Is(<-fatalCh, errSlotStuck) ||
			!errors.Is(again, context.Canceled) || ctx.Err() == nil {
			t.Fatalf("fail: again=%v ctx=%v", again, ctx.Err())
		}
	}
}
