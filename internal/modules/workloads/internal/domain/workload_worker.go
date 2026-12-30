// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// CheckWorkerPlatform says what a named worker can do on platform, which has its
// name from a release, such as darwin_arm64. Nil means that it takes launches,
// [workloads.ErrWorkerNoLaunches] that it only reports, and [workloads.ErrWorkerPlatform] that it
// can't run at all.
func CheckWorkerPlatform(platform string) error {
	switch {
	case strings.HasPrefix(platform, "darwin_"):
		return nil
	case strings.HasPrefix(platform, "linux_"):
		return workloads.ErrWorkerNoLaunches
	default:
		return workloads.ErrWorkerPlatform
	}
}
