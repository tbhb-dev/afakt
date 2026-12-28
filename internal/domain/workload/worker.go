// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"regexp"
	"strings"
)

// ErrWorkerPlatform means that this system can't run a named worker yet.
const ErrWorkerPlatform Error = "named workers need macOS for now"

var workerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }

// CheckWorkerPlatform returns [ErrWorkerPlatform] unless a named worker can run on
// platform, which has its name from a release, such as darwin_arm64.
func CheckWorkerPlatform(platform string) error {
	if strings.HasPrefix(platform, "darwin_") {
		return nil
	}

	return ErrWorkerPlatform
}
