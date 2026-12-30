// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of the module github.
package faults

import "go.tbhb.dev/afakt/internal/modules/faults"

// EventStreamUnavailable is a stream that could not be set up.
func EventStreamUnavailable() faults.FailureMode {
	return faults.NewFailureMode("event-stream-unavailable")
}

// All returns each fault of the module.
func All() []faults.FailureMode { return []faults.FailureMode{EventStreamUnavailable()} }
