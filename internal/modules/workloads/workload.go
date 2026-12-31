// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"encoding/json/v2"
	"net/netip"
	"strings"
	"time"
)

// WorkloadRecord is one workload on the server. A missing time is zero.
type WorkloadRecord struct {
	ID, ProjectID, Name string
	// FirstInstanceID is the instance that was recorded with the workload.
	FirstInstanceID string
	Spec            StoredSpec
	// StdinContent is the input that a new workload refers to. Only a creation
	// sets it, and a read leaves it nil.
	StdinContent    *ContentRef
	CreatedAt       time.Time
	FirstClaimedAt  time.Time
	TTL             time.Duration
	LastReservation int64
	WorkerID        string
	State           State
	// Reason says why the server ended the workload without a plan.
	Reason                 string
	TerminationRequestedAt time.Time
	TerminatedAt, EndedAt  time.Time
	Revision               uint64
	// DeletionWorkerID is the worker that has yet to say that it has removed the
	// workload's files, and DeletionControl the number of that deletion among the
	// worker's instructions. Both are empty without one. A terminated workload
	// keeps a removed worker here that never said so, without a number.
	DeletionWorkerID string
	DeletionControl  int64
	// FilesLeft is what the last deletion couldn't remove. Its zero value is none.
	FilesLeft FilesLeft
}

// AbandonedBy is the worker that claimed a terminated workload and was removed
// before it said that the files are gone, so they may still be on its computer.
// Empty is none.
func (w WorkloadRecord) AbandonedBy() string {
	if w.State != WorkloadTerminated || w.DeletionWorkerID != w.WorkerID {
		return ""
	}

	return w.WorkerID
}

// StoredSpec is the complete JSON document for one job. It includes private
// commands and credential references.
type StoredSpec string

// DeleteWhenEnded says whether the workload was created to be deleted once its
// instance has ended. A document that nobody can read says no.
func (s StoredSpec) DeleteWhenEnded() bool {
	var spec JobSpec

	return json.Unmarshal([]byte(s), &spec) == nil && spec.DeleteWhenEnded
}

// State describes the whole workload, including the time between instances.
type State string

// WorkloadTerminated is final. A lost workload can only be terminated.
const (
	WorkloadWaiting      State = "waiting"
	WorkloadProvisioning State = "provisioning"
	WorkloadCreated      State = "created"
	WorkloadRunning      State = "running"
	WorkloadExited       State = "exited"
	WorkloadTerminating  State = "terminating"
	WorkloadTerminated   State = "terminated"
	WorkloadQuarantined  State = "quarantined"
	WorkloadLost         State = "lost"
)

// RequestNamespace keeps the request keys of two kinds of callers apart, so
// that neither can reach the other's instances.
type RequestNamespace string

// A caller sends its own keys in APIRequests. The server makes up the keys of
// InternalRequests.
const (
	APIRequests      RequestNamespace = "api"
	InternalRequests RequestNamespace = "internal"
)

// Instance records one use of a workload. Its command is private JSON. A zero
// deadline, number or time means it has not been set.
type Instance struct {
	ID, WorkloadID, ProjectID string
	RequestNamespace          RequestNamespace
	RequestKey, RequestDigest string
	CreatedAt, Age            time.Time
	Command                   string
	ActiveDeadline            time.Duration
	Exclusive                 bool
	ExclusiveText             *string
	State                     InstanceState
	// The reservation stays on an instance that has ended, if it had one.
	WorkerID                       string
	Reservation                    int64
	ReservedAt, ClaimedAt          time.Time
	StartedAt, FinishedAt, EndedAt time.Time
	StopRequestedAt                time.Time
	StopReason                     string
	// A claimed instance can have an outcome before its cleanup is confirmed.
	Outcome  Outcome
	Reason   string
	ExitCode *int
	// The last time that a worker didn't take the instance: its name, the reason and
	// its text. Refusals counts the failed tries, and RetryAfter is when the
	// next one is due.
	RefusedBy, RefusalReason, RefusalMessage string
	Refusals                                 int
	RetryAfter                               time.Time
	// WorkerReportedAt is when the worker of the reservation last reported.
	WorkerReportedAt time.Time
	// OutputMissing says that some output of the instance is gone for good.
	OutputMissing  bool
	Stdout, Stderr Output
	Revision       uint64
}

// Outcome says how one instance ended. An empty one isn't known yet.
type Outcome string

// Only a succeeded instance has to have the exit code zero.
const (
	OutcomeSucceeded Outcome = "succeeded"
	OutcomeFailed    Outcome = "failed"
	OutcomeStopped   Outcome = "stopped"
	OutcomeLost      Outcome = "lost"
)

// InstanceState describes one instance.
type InstanceState string

// Only InstanceEnded allows a new instance.
const (
	InstanceHeld      InstanceState = "held"
	InstanceWaiting   InstanceState = "waiting"
	InstanceReserved  InstanceState = "reserved"
	InstanceWithdrawn InstanceState = "withdrawn"
	InstanceClaimed   InstanceState = "claimed"
	InstanceEnded     InstanceState = "ended"
)

// WorkloadSpec describes the requested guest.
type WorkloadSpec struct {
	ImageRef  string
	Resources WorkloadResources
	Labels    map[string]string
	// Command is the main process of a local workload. It may hold secrets, so
	// it's never logged. Empty keeps the workload running until it's deleted,
	// unless ImageCommand is set.
	Command []string `json:"command,omitempty"`
	// ImageCommand runs the image's own command as the main process. Command is
	// empty then. Without both, the container is held open.
	ImageCommand bool `json:"image_command,omitempty"` //nolint:tagliatelle // naming-004
	// Streams sets input and a terminal for the main process of a local workload.
	Streams Streams `json:"streams,omitzero"`
	// AllowPrivate lists private IPv4 targets a local workload may connect to.
	//nolint:tagliatelle // The boot record uses snake case JSON fields.
	AllowPrivate []netip.AddrPort `json:"allow_private,omitempty"`
}

// Streams is what the main process of a local workload has besides its output.
type Streams struct {
	Input bool `json:"input,omitempty"` // Keep the input open for the caller.
	// Terminal is the type of its terminal, such as xterm-256color. Empty is none.
	Terminal string `json:"terminal,omitempty"`
}

// WorkloadResources describes guest capacity.
type WorkloadResources struct {
	VCPUs       int
	MemoryBytes int64
	Disks       DiskSizes
}

// Exit reports a completed command.
type Exit struct{ Code int }

// TerminalSize gives the dimensions of a terminal.
type TerminalSize struct{ Rows, Columns uint16 }

// Command specifies argv, environment overrides and working directory.
type Command struct {
	TTY       bool
	Args, Env []string
	Dir       string
	Size      *TerminalSize
}

// Signal identifies a guest process signal.
type Signal string

// Supported process signals.
const (
	Interrupt Signal = "INT"
	Terminate Signal = "TERM"
	Hangup    Signal = "HUP"
	Kill      Signal = "KILL"
)

// LocalState says whether a local workload's supervisor and main process are there.
type LocalState string

// States of a local workload.
const (
	LocalRunning LocalState = "running" // A process holds the workload, even while it boots.
	LocalExited  LocalState = "exited"  // Its main process has ended.
	LocalLost    LocalState = "lost"    // The supervisor ended first. The disks remain.
	LocalUnknown LocalState = "unknown" // The records don't say.
)

// LocalOptions are the settings of a new workload on this machine.
type LocalOptions struct {
	Image string // Empty means the default image.
	//exhaustruct:optional
	Disks DiskSizes
	//exhaustruct:optional
	LLMProfile string // The profile for model requests, as PROVIDER:NAME. Empty means none.
	//exhaustruct:optional
	Repository string // Path to a repository to copy into /workspace. Empty means none.
	//exhaustruct:optional
	AllowPrivate []netip.AddrPort // Private IPv4 ADDRESS:PORT targets to allow.

	//exhaustruct:optional
	Worker string // The worker that asked for the workload, if any.
}

// BundleInfo describes a bundle of one commit of a repository, with its history.
type BundleInfo struct {
	Size       int64
	Source     string   // The commit in the person's repository.
	Commit     string   // The commit in the bundle, the same as Source.
	Format     string   // sha1 or sha256
	Submodules []string // Their paths. The bundle doesn't have their files.
}

// CommitFormat returns the format of a commit's whole ID in lowercase, sha1 or sha256. It
// returns "" for anything else.
func CommitFormat(commit string) string {
	const sha1, sha256 = 40, 64 // Digits.

	switch {
	case strings.Trim(commit, "0123456789abcdef") != "":
		return ""
	case len(commit) == sha1:
		return "sha1"
	case len(commit) == sha256:
		return "sha256"
	default:
		return ""
	}
}

// LocalRun describes a workload launched for a foreground run.
type LocalRun struct {
	Options LocalOptions
	Command []string
	Remove  bool
	Streams Streams
}

// Local describes a workload on this machine.
type Local struct {
	ID    string     `json:"id"`
	State LocalState `json:"state"`
	//nolint:tagliatelle // CLI output keeps exit code in snake case JSON.
	ExitCode *int   `json:"exit_code,omitempty"` // Unset while it runs, or if nobody knows it.
	Image    string `json:"image,omitempty"`     // Empty only when a record is damaged.
	//nolint:tagliatelle // CLI output keeps creation time in snake case JSON.
	CreatedAt time.Time `json:"created_at,omitzero"` // Zero only when a record is damaged.
	//nolint:tagliatelle // CLI output keeps LLM profile in snake case JSON.
	LLMProfile string `json:"llm_profile,omitempty"` // The saved PROVIDER:NAME reference.
}

// LocalView describes one workload on this machine in detail. A field that no
// record gives is left empty.
type LocalView struct {
	Local

	//nolint:tagliatelle // CLI output keeps image digest in snake case JSON.
	ImageDigest string `json:"image_digest,omitempty"`
	//nolint:tagliatelle // CLI output keeps VM image in snake case JSON.
	VMImage string `json:"vm_image,omitempty"` // With its digest.
	//nolint:tagliatelle // CLI output keeps command flag in snake case JSON.
	HasCommand *bool       `json:"has_command,omitempty"`
	Command    []string    `json:"command,omitempty"` // May hold something private.
	Disks      []LocalDisk `json:"disks"`
	Folder     string      `json:"folder"`
	Log        string      `json:"log"`
	Damaged    []Damage    `json:"damaged,omitempty"`
}

// LocalDisk is one disk of a local workload.
type LocalDisk struct {
	Name string `json:"name"`
	//nolint:tagliatelle // CLI output keeps disk size in snake case JSON.
	SizeBytes int64 `json:"size_bytes"`
	//nolint:tagliatelle // CLI output keeps used bytes in snake case JSON.
	UsedBytes int64 `json:"used_bytes"` // The blocks that it has on this machine.
}

// Damage names a record that couldn't be read.
type Damage struct {
	Record string `json:"record"` // Its path in the workload's folder.
	Reason string `json:"reason"`
}

// Locks is what one look at the locks of a worker's slot found.
type Locks struct {
	Held   []string // The workload of each lock that a supervisor holds.
	Unread error    // Why a lock couldn't be read or tried.
}
