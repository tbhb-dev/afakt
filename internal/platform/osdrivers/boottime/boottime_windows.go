// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottime

import (
	"time"

	"golang.org/x/sys/windows"
)

// GetTickCount64 goes on while the computer sleeps.
func now() (time.Duration, error) { return windows.DurationSinceBoot(), nil }
