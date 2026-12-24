// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"errors"
	"time"
)

// State is what the code that met a fault does about it.
type State string

const (
	// Handling means that the code is still trying, within its limits.
	Handling State = "handling"
	// Unresolved means that the code gave up.
	Unresolved State = "unresolved"
	// Ended means that a later try didn't meet the fault anymore.
	Ended State = "ended"
)

// Report is one change in the state of a fault.
type Report struct {
	Fault     Fault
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

// history turns the results of tries into reports.
type history struct {
	opts  Options
	tries int //exhaustruct:optional
	// The limit passed in the last try, so nobody knows whether an earlier fault is over.
	cut bool //exhaustruct:optional
	// The fault of the last try. It has no Fault if there was none.
	open Report //exhaustruct:optional
}

// note reports what changed with err, the result of the last try. If err names a fault, it's now in state.
func (h *history) note(ctx context.Context, state State, err error) {
	named, isNamed := errors.AsType[*faultError](err)

	met := h.open.Fault.name != ""
	if met && (!isNamed || named.fault != h.open.Fault) {
		if h.cut {
			h.report(ctx, Unresolved)
		} else {
			h.report(ctx, Ended)
		}

		met = false
	}

	if !isNamed {
		return
	}

	if !met {
		h.open = Report{
			Fault: named.fault, Subject: h.opts.Subject, State: state, Since: time.Now(),
			Tries: h.tries, LastError: "", Source: h.opts.Operation,
		}
	}

	h.open.LastError = named.err.Error()

	if !met || state != Handling {
		h.report(ctx, state)
	}
}

func (h *history) report(ctx context.Context, state State) {
	h.open.State, h.open.Tries = state, h.tries

	if h.opts.Reporter != nil {
		h.opts.Reporter.Report(ctx, h.open)
	}
}
