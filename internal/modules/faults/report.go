// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"cmp"
	"context"
	"errors"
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

// history keeps the faults that the tries met, and reports what became of them.
type history struct {
	opts  Options
	tries int       //exhaustruct:optional
	open  []*Report //exhaustruct:optional
}

// meet keeps the fault that err names. It returns the report of a new one, and nil otherwise.
func (h *history) meet(err error) *Report {
	named, ok := errors.AsType[*faultError](err)
	if !ok {
		return nil
	}

	subject := cmp.Or(named.subject, h.opts.Subject)

	for _, known := range h.open {
		if known.Fault == named.fault && known.Subject == subject {
			known.LastError = named.err.Error()

			return nil
		}
	}

	report := &Report{
		Fault: named.fault, Subject: subject, State: Handling, Since: time.Now(),
		Tries: h.tries, LastError: named.err.Error(), Source: h.opts.Operation,
	}
	h.open = append(h.open, report)

	return report
}

// retry notes that another try follows err.
func (h *history) retry(ctx context.Context, err error) {
	if report := h.meet(err); report != nil && !errors.Is(ctx.Err(), context.Canceled) {
		h.report(ctx, report, Handling)
	}
}

// finish notes that err is the last result, and returns what it means. It looks at ctx only once, so that the reports,
// the span, and the caller's error agree. Only a try that worked shows that the faults are over.
func (h *history) finish(ctx context.Context, err error) outcome {
	h.meet(err)

	result, state := failed, Unresolved

	switch {
	case err == nil && h.tries > 1:
		result, state = recovered, Ended
	case err == nil:
		result = worked
	case errors.Is(ctx.Err(), context.Canceled):
		return canceled // This caller wants no more news of a failure.
	}

	for _, report := range h.open {
		h.report(ctx, report, state)
	}

	return result
}

func (h *history) report(ctx context.Context, report *Report, state State) {
	if h.opts.Reporter == nil {
		return
	}

	report.State, report.Tries = state, h.tries
	h.opts.Reporter.Report(ctx, *report)
}
