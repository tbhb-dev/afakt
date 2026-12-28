// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Safety: only a Mac runs a named worker, and the refusal says so.
func TestCheckWorkerPlatform(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]error{
		"darwin_arm64": nil, "linux_amd64": workload.ErrWorkerPlatform,
		"windows_amd64": workload.ErrWorkerPlatform, "": workload.ErrWorkerPlatform,
	} {
		err := workload.CheckWorkerPlatform(platform)
		if !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", platform, err, want)
		}
	}
}

func TestValidWorkerName(t *testing.T) {
	t.Parallel()

	if !workload.ValidWorkerName("alpha") || workload.ValidWorkerName("Bad") {
		t.Fatal("ValidWorkerName mismatch")
	}
}
