// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"maps"
	"regexp"
	"time"
)

// Silence is how long a worker may go without a report and still count as reporting.
const Silence = 30 * time.Second

// The values of the Ready condition.
const (
	ReadyTrue    = "true"
	ReadyFalse   = "false"
	ReadyUnknown = "unknown"
)

// HyperVGroup is the isolation level of a worker whose account controls every virtual
// machine on its computer. A worker with the isolation that afakt gives by default has none.
const HyperVGroup = "Hyper-V group"

// The reasons that the server gives. A worker's own reason comes from its report.
const (
	NoReports       = "NoReports"
	VersionMismatch = "VersionMismatch"
	// NotPolling is a worker that reports, but takes no work from its queue.
	NotPolling = "NotPolling"
)

// Unpolled is a worker that's marked as NotPolling since a time.
type Unpolled struct {
	ID    string
	Since time.Time
}

// Condition says whether a worker is ready, and why it isn't. A ready one has no reason.
type Condition struct{ Status, Reason string }

// WorkerRecord is what the server knows about a worker that nobody has removed. Its report is
// the last one, without the numbers that order reports.
type WorkerRecord struct {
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
func (r WorkerRecord) Labels() map[string]string {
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
func (r WorkerRecord) ConditionAt(now time.Time, serverVersion string) Condition {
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

// Worker is a record and whether the worker is ready now.
type Worker struct {
	WorkerRecord

	Ready Condition // No column has it. Each read works it out.
	// Held is what the server has on the worker. Only a view of one worker has it.
	Held Held
}

// Report contains the worker's part of its record. An empty reason means ready.
type Report struct {
	ID, Name, Version            string
	OS, Architecture, Hypervisor string
	// IsolationLevel is empty unless the isolation is weaker than afakt gives by default.
	IsolationLevel        string
	Run                   int64
	Sequence              int
	Capacity, Allocatable WorkerResources
	OverheadMemoryBytes   int64
	NotReadyReason        string
	// Instances has the instances on the worker, and Complete says that it has all of them.
	Instances []InstanceReport
	Complete  bool
	// Control is the last control number that the worker has stored. It's nil if
	// the report has none.
	Control *int64
}

// WorkerResources describes the size of the computer or the part available for workloads.
type WorkerResources struct {
	CPUs        int
	MemoryBytes int64
	Workloads   int
}

// Less returns what remains of r for workloads after the owner's reserve of
// processors and memory, neither of which is negative. It's never below zero.
func (r WorkerResources) Less(reserve WorkerResources) WorkerResources {
	r.CPUs = max(r.CPUs-reserve.CPUs, 0)
	r.MemoryBytes = max(r.MemoryBytes-reserve.MemoryBytes, 0)

	return r
}

// Newer reports whether a report follows the saved one, counting runs first.
func Newer(run, sequence, lastRun, lastSequence int64) bool {
	return run > lastRun || run == lastRun && sequence > lastSequence
}

// The operations of a change to labels, as in JSON Patch.
const (
	LabelAdd     = "add"     // Sets the label, also one that's there.
	LabelReplace = "replace" // Sets a label that's there.
	LabelRemove  = "remove"  // Removes a label that's there.
)

var (
	labelKey   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,62}$`)
	labelValue = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,63}$`)
)

// LabelChange is one change to the labels that people set. A removal has no value.
// An empty value is a value, so a label with one isn't a missing label.
type LabelChange struct{ Op, Key, Value string }

// OwnLabel reports whether the worker itself sets the label with this key, so that
// no person can.
func OwnLabel(key string) bool {
	return key == "os" || key == "architecture" || key == "hypervisor"
}

// Check fails with [ErrInvalidLabel] unless a person can ask for this change.
func (c LabelChange) Check() error {
	sets := c.Op == LabelAdd || c.Op == LabelReplace
	removes := c.Op == LabelRemove && c.Value == ""

	if !sets && !removes || OwnLabel(c.Key) || !labelKey.MatchString(c.Key) ||
		!labelValue.MatchString(c.Value) {
		return ErrInvalidLabel
	}

	return nil
}

// HeldWorkload is a workload that the server still has on a worker. Its name can
// be empty.
type HeldWorkload struct{ ID, Name, State string }

// Held is what the server still has on a worker. Total counts the workloads.
type Held struct {
	Workloads []HeldWorkload
	Total     int
}

// Removal is one worker that the server has removed. Lost are the workloads
// that it has marked as lost. Their disks are still on the worker's computer.
type Removal struct {
	ID, Name string
	Lost     Held
}

var workerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }
