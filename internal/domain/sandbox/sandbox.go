// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sandbox models guest resources, leases and execution.
package sandbox

import "time"

// Sandbox binds a guest specification to its lease.
type Sandbox struct {
	ID    string
	Spec  SandboxSpec
	Lease Lease
}

// SandboxSpec describes the requested guest and lease limits.
type SandboxSpec struct { //nolint:revive // SandboxSpec is the shared domain term.
	ImageRef         string
	Workspace        *Workspace // nil requests a blank disk.
	Resources        Resources
	Egress           EgressMode
	DeclaredPorts    []uint16
	TTL, IdleTimeout time.Duration // Zero disables the corresponding deadline.
	Labels           map[string]string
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

// PortSource records how a listener became known.
type PortSource string

// Sources of port information.
const (
	Declared   PortSource = "declared"
	Discovered PortSource = "discovered"
)

// ExposedPort records authorization independently of discovery.
type ExposedPort struct {
	Port       uint16
	Source     PortSource
	Authorized bool
}

type (
	// PortEvent reports a listener change without granting access.
	PortEvent interface{ portEvent() }
	// PortListening reports a new listener.
	PortListening struct{ Port uint16 }
	// PortClosed reports a listener disappearing.
	PortClosed struct{ Port uint16 }
)

func (PortListening) portEvent() {}
func (PortClosed) portEvent()    {}

type (
	// Exit reports a completed command.
	Exit struct{ Code int }
	// LeaseExpired identifies a lease that hit its deadline.
	LeaseExpired struct{ LeaseID string }
)

// Command specifies argv, environment overrides and working directory.
type Command struct {
	TTY       bool
	Args, Env []string
	Dir       string
}

// Signal identifies a guest process signal.
type Signal string

// Supported process signals.
const (
	Interrupt Signal = "INT"
	Terminate Signal = "TERM"
	Kill      Signal = "KILL"
)

// Error is a comparable driver failure.
type Error string

func (e Error) Error() string { return string(e) }

// Driver errors.
const (
	ErrStopped         Error = "sandbox stopped"
	ErrArchiveTooLarge Error = "archive exceeds byte limit"
	ErrUnsupported     Error = "unsupported sandbox operation"
)
