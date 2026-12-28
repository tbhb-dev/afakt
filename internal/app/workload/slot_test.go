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

// waited is a slot that says when something waits for it.
type waited struct{}

func (waited) Wait(context.Context, func(string, ...any), string) error { return errWaited }

// Safety: a platform without named workers is refused before anything waits.
func TestWorkerSlot(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]error{
		"darwin_arm64": errWaited, "linux_amd64": workload.ErrWorkerPlatform,
		"windows_amd64": workload.ErrWorkerPlatform,
	} {
		err := app.WorkerSlot{Slot: waited{}, Platform: platform}.Wait(t.Context(), t.Logf, "alpha")
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", platform, err, want)
		}
	}
}
