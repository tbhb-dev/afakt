// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"regexp"
	"strings"
)

// ErrWorkerPlatform means that this platform doesn't support a named worker.
const ErrWorkerPlatform Error = "this platform doesn't support a named worker"

// ErrWorkerNoLaunches means that a named worker reports to its server, but takes
// no launches.
const ErrWorkerNoLaunches Error = "named workers on Linux report, but take no launches yet"

var workerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// Locks is what one look at the locks of a worker's slot found.
type Locks struct {
	Held   []string // The workload of each lock that a supervisor holds.
	Unread error    // Why a lock couldn't be read or tried.
}

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }

// CheckWorkerPlatform says what a named worker can do on platform, which has its
// name from a release, such as darwin_arm64. Nil means that it takes launches,
// [ErrWorkerNoLaunches] that it only reports, and [ErrWorkerPlatform] that it
// can't run at all.
func CheckWorkerPlatform(platform string) error {
	switch {
	case strings.HasPrefix(platform, "darwin_"):
		return nil
	case strings.HasPrefix(platform, "linux_"):
		return ErrWorkerNoLaunches
	default:
		return ErrWorkerPlatform
	}
}
