// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"log/slog"
	"time"
)

// State is what the code that met a fault does about it.
type State string

const (
	// Handling means that the code is still trying, within its limits.
	Handling State = "handling"
	// Unresolved means that the code gave up.
	Unresolved State = "unresolved"
	// Ended means that a later try worked.
	Ended State = "ended"
)

// Report is one change in the state of a fault.
type Report struct {
	Fault     FailureMode
	Subject   string // What has the fault, such as a registry's host.
	State     State
	Since     time.Time // When the code first met the fault.
	Tries     int       // How many tries there were so far.
	LastError string    // The text of the last error with this fault, without the fault's name and the subject.
	Source    string    // The operation that met the fault.
}

// Reporter takes reports. It can't fail, and never waits for a network.
type Reporter interface {
	Report(ctx context.Context, report Report)
}

// LogReporter writes each report as one line to Log.
type LogReporter struct{ Log *slog.Logger }

// Report writes a fault that nobody could fix as an error, and one that's still handled as a warning.
func (r LogReporter) Report(ctx context.Context, report Report) {
	level := slog.LevelInfo

	switch report.State {
	case Handling:
		level = slog.LevelWarn
	case Unresolved:
		level = slog.LevelError
	case Ended:
	}

	r.Log.LogAttrs(ctx, level, "fault",
		slog.String("fault", report.Fault.String()), slog.String("subject", report.Subject),
		slog.String("state", string(report.State)), slog.Time("since", report.Since),
		slog.Int("tries", report.Tries), slog.String("last_error", report.LastError),
		slog.String("source", report.Source))
}
