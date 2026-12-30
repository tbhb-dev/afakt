// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"errors"
	"maps"
	"time"
)

// ErrNotFound means that no worker has this name or ID, or that somebody removed it.
var ErrNotFound = errors.New("worker not found")

// ErrStale means that the worker with this ID isn't at this revision.
var ErrStale = errors.New("worker changed")

// ErrRemoved means that somebody removed the worker with this ID. It never comes back.
var ErrRemoved = errors.New("worker removed")

// Silence is how long a worker may go without a report and still count as reporting.
const Silence = 30 * time.Second

// The values of the Ready condition.
const (
	ReadyTrue    = "true"
	ReadyFalse   = "false"
	ReadyUnknown = "unknown"
)

// The reasons that the server gives. A worker's own reason comes from its report.
const (
	NoReports       = "NoReports"
	VersionMismatch = "VersionMismatch"
	// NotPolling is a worker that reports, but takes no work from its queue.
	NotPolling = "NotPolling"
)

// PollQueue is the Temporal task queue that the worker with this ID takes its
// workloads from. Its poller there has the worker's ID as its identity.
func PollQueue(id string) string { return "workloads/" + id }

// Unpolled is a worker that's marked as NotPolling since a time.
type Unpolled struct {
	ID    string
	Since time.Time
}

// Condition says whether a worker is ready, and why it isn't. A ready one has no reason.
type Condition struct{ Status, Reason string }

// Record is what the server knows about a worker that nobody has removed. Its report is
// the last one, without the numbers that order reports.
type Record struct {
	Report

	Revision      uint64 // Grows when a person changes the worker. A report leaves it alone.
	Unschedulable bool
	UserLabels    map[string]string // The ones that people set.
	ReportedAt    time.Time
	// NotPollingSince is when the server last found the worker not to take work.
	// It's zero once the worker has polled its queue after that.
	NotPollingSince time.Time
}

// Labels joins the labels that people set with the ones that describe the computer.
// The worker's own win.
func (r Record) Labels() map[string]string {
	all := make(map[string]string)
	maps.Copy(all, r.UserLabels)
	all["os"], all["architecture"], all["hypervisor"] = r.OS, r.Architecture, r.Hypervisor

	return all
}

// VersionMatches reports whether a worker of this version works with a server of that
// one. They have to be the same, so dev matches only dev.
func VersionMatches(worker, server string) bool { return worker == server }

// ConditionAt returns whether a worker is ready at now, on a server with this version.
// After more than [Silence] without a report, nobody knows. A worker of another version
// isn't ready, and neither is one that takes no work. Otherwise, its own reason
// counts.
func (r Record) ConditionAt(now time.Time, serverVersion string) Condition {
	switch {
	case now.Sub(r.ReportedAt) > Silence:
		return Condition{ReadyUnknown, NoReports}
	case !VersionMatches(r.Version, serverVersion):
		return Condition{ReadyFalse, VersionMismatch}
	case !r.NotPollingSince.IsZero():
		return Condition{ReadyFalse, NotPolling}
	case r.NotReadyReason != "":
		return Condition{ReadyFalse, r.NotReadyReason}
	default:
		return Condition{ReadyTrue, ""}
	}
}
