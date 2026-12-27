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

var errWait = errors.New("wait failed")

// Safety: a platform without named workers is refused before anything waits.
func TestReadyWorker(t *testing.T) {
	t.Parallel()

	for label, test := range map[string]struct {
		name, platform string
		want           error
		waits          bool
	}{
		"named on a Mac":     {"mac", "darwin_arm64", errWait, true},
		"named on Linux":     {"linux-host", "linux_amd64", workload.ErrWorkerPlatform, false},
		"named on Windows":   {"windows-host", "windows_amd64", workload.ErrWorkerPlatform, false},
		"unnamed on a Mac":   {"", "darwin_arm64", nil, false},
		"unnamed on Windows": {"", "windows_amd64", nil, false},
	} {
		waited := false
		err := app.ReadyWorker(t.Context(), test.platform, t.Logf, test.name,
			func(_ context.Context, _ func(string, ...any), name string) error {
				waited = name == test.name

				return errWait
			})

		if !errors.Is(err, test.want) || waited != test.waits {
			t.Errorf("%s: got %v, waited %t", label, err, waited)
		}
	}
}
