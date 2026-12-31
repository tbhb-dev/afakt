// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: only a worker on a Mac takes launches. One on Linux only reports, and
// other platforms have no named worker.
func TestCheckWorkerPlatform(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]error{
		"darwin_arm64": nil, "darwin_amd64": nil,
		"linux_amd64": workloads.ErrWorkerNoLaunches, "linux_arm64": workloads.ErrWorkerNoLaunches,
		"windows_amd64": workloads.ErrWorkerPlatform, "": workloads.ErrWorkerPlatform,
	} {
		err := domain.CheckWorkerPlatform(platform)
		if !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", platform, err, want)
		}
	}
}
