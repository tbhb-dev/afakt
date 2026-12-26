// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload models guest resources, leases and execution. A decoded
// caller specification isn't checked for meaning.
package workload

import (
	"net/netip"
	"time"
)

// Workload is a guest resource with its own lifecycle and lease generation.
type Workload struct {
	ID, WorkspaceID string
	Spec            WorkloadSpec
	State           State
	Generation      uint64
}

// Resource holds a workload and its persistent resource identity.
type Resource struct {
	Workload        Workload
	ProjectID, Type string
	Revision        int64
}

// NewWorkload constructs a workload in its initial provisioning state.
func NewWorkload(id, workspaceID string, spec WorkloadSpec, generation uint64) Workload {
	return Workload{
		ID: id, WorkspaceID: workspaceID, Spec: spec,
		State: WorkloadProvisioning, Generation: generation,
	}
}

// Owner returns the fence for this workload's current lease generation.
func (w Workload) Owner() Owner {
	return Owner{WorkloadID: w.ID, Generation: w.Generation}
}

// Owner identifies the worker authority on the private supervisor socket.
type Owner struct {
	WorkloadID string `json:"workload"`
	Generation uint64 `json:"generation"`
}

// WorkloadSpec describes the requested guest and lease limits.
type WorkloadSpec struct { //nolint:revive // WorkloadSpec is the shared domain term.
	Owner            Owner `json:"-"` // Adoption must match the immutable boot record.
	ImageRef         string
	Workspace        *Workspace // nil requests a blank disk.
	Resources        Resources
	Egress           EgressMode
	DeclaredPorts    []uint16
	TTL, IdleTimeout time.Duration // Zero disables the corresponding deadline.
	Labels           map[string]string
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
	VCPUs                  int
	MemoryBytes, DiskBytes int64
	Arch                   string
	Docker                 bool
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

type (
	// Exit reports a completed command.
	Exit struct{ Code int }
	// LeaseExpired identifies a lease that hit its deadline.
	LeaseExpired struct{ LeaseID string }
)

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

// Error is a comparable provider failure.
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
)
