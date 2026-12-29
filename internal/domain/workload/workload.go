// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload models guest resources, leases and execution. A decoded
// caller specification isn't checked for meaning.
package workload

import "net/netip"

// WorkloadSpec describes the requested guest.
type WorkloadSpec struct { //nolint:revive // WorkloadSpec is the shared domain term.
	ImageRef      string
	Workspace     *Workspace // nil requests a blank disk.
	Resources     Resources
	Egress        EgressMode
	DeclaredPorts []uint16
	Labels        map[string]string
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

// Workspace seeds a disk from a warm artifact and Git ref.
type Workspace struct {
	ArtifactDigest, GitRef string
}

// Resources describes guest capacity and capabilities.
type Resources struct {
	VCPUs       int
	MemoryBytes int64
	Disks       DiskSizes
	Arch        string
	Docker      bool
}

// EgressMode selects the outbound network policy.
type EgressMode string

// Outbound network modes.
const (
	EgressDenied EgressMode = "denied"
	EgressOpen   EgressMode = "open"
	EgressPolicy EgressMode = "policy"
)

// ExposedPort is a declared port. Declaring one doesn't authorize it.
type ExposedPort struct {
	Port       uint16
	Authorized bool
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

// KilledStatus is the exit status of a process that a kill ended: 128 and the number
// of SIGKILL, which is 9 on every system that runs a guest.
const KilledStatus = 128 + 9

// Error is a comparable failure of a provider or of an image pull.
type Error string

func (e Error) Error() string { return string(e) }

// VMProvider errors.
const (
	ErrStopped         Error = "workload stopped"
	ErrArchiveTooLarge Error = "archive exceeds byte limit"
	ErrUnsupported     Error = "unsupported workload operation"
	ErrImage           Error = "workload image not ready" // A launch couldn't fetch or make it.
	ErrUnsaved         Error = "guest stopped before it saved its disks: unwritten data is lost"
	ErrFilesLeft       Error = "workload stopped, but not all its files were deleted"
	// ErrNotStarted marks a failure after which the main process certainly didn't run.
	ErrNotStarted Error = "the main process didn't start"
	// ErrNotCheckedOut marks a workload that ended without a checkout of its repository.
	ErrNotCheckedOut Error = "the repository wasn't checked out, so the command didn't start"
)
