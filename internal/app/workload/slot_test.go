// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"errors"
	"testing"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errWaited = errors.New("waited")

// waitedSlot counts how often something waits for it.
type waitedSlot struct{ waits int }

func (s *waitedSlot) Wait(context.Context, func(string, ...any), string) error {
	s.waits++

	return errWaited
}

// Safety: a platform whose workers take no launches is refused before anything
// waits for a slot.
func TestWorkerSlot(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]struct {
		err   error
		waits int
	}{
		"darwin_arm64":  {errWaited, 1},
		"linux_amd64":   {workload.ErrWorkerNoLaunches, 0},
		"windows_amd64": {workload.ErrWorkerPlatform, 0},
	} {
		var slot waitedSlot

		err := app.WorkerSlot{Slot: &slot, Platform: platform}.Wait(t.Context(), t.Logf, "alpha")
		if !errors.Is(err, want.err) || slot.waits != want.waits {
			t.Errorf("%s: got %v after %d waits, want %v after %d",
				platform, err, slot.waits, want.err, want.waits)
		}
	}
}
