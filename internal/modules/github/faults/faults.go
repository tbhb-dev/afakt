// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of the module github.
package faults

import "go.tbhb.dev/afakt/internal/platform/faults"

// EventStreamUnavailable names the fault for a stream that could not be set up.
const EventStreamUnavailable = "event-stream-unavailable"

// All returns each fault of the module.
func All() []faults.Fault { return []faults.Fault{faults.Declare(EventStreamUnavailable)} }
