// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of the module github.
package faults

import "go.tbhb.dev/afakt/internal/platform/faults"

// EventStreamUnavailable says that the stream for external events isn't set up.
//
//nolint:gochecknoglobals // A module declares its faults as exported values.
var EventStreamUnavailable = faults.Declare("event-stream-unavailable")

// All returns each fault of the module.
func All() []faults.Fault { return []faults.Fault{EventStreamUnavailable} }
