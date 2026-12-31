// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package boottime is a clock that never jumps and that goes on while the computer sleeps.
package boottime

import "time"

// Now returns the time since a fixed point, such as the start of the computer, with the time that the computer slept.
// Only the difference of two results means something.
func Now() (time.Duration, error) { return now() }
