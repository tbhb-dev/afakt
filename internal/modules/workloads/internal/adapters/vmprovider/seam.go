// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// ErrDisconnected is why a [Session] ended whose guest's connection ended without a fault that's known. The
// supervisor then finds out what it was.
var ErrDisconnected = errors.New("the guest's connection ended")

// Model is how a workload's guest gets to its model. The boot record has it, so
// it has no secret.
type Model struct {
	Profile string // The LLM profile, as PROVIDER:NAME.
	Socket  string // The server's link.sock.
	Log     string // The file for the guest's connections. A deletion keeps it.
}

// Session is a started workload, as the supervisor sees it.
type Session interface {
	control.Backend
	Ended() <-chan struct{}
	Err() error
	Save(ctx context.Context) error
	// Patch writes the patch from the commit to the files of the workspace to out.
	Patch(ctx context.Context, from string, out io.Writer) error
	Watch(ctx context.Context, every time.Duration, log io.Writer)
	MainOutputDone() <-chan struct{}
	Close()
}

// Boot is what a supervisor hands to [Supervise] before the machine boots.
type Boot struct {
	ID         string
	InstanceID string
	// Access is what the supervisor reaches the workload API with.
	Access       handover.Access
	Receipt      workloads.Receipt
	ServerSocket string
	// Machine boots the virtual machine, and returns where its guest connects.
	// Supervise calls it at most once, after everything that has to be there first.
	Machine  func(context.Context) (net.Listener, error)
	Identity bootfiles.Identity
	Create   workloads.GuestContainer
	// Input is the whole standard input of the main process, checked against
	// Receipt.StdinContent. Without one there, the process has no input.
	Input        []byte
	AllowPrivate []netip.AddrPort
	Model        *Model
	SignedIn     func()
	OnAttach     func() bool
	Created      func() error
	Ran          func()
	Exited       func(code int)
	// Hydrated gets the commit that the workspace started with.
	//exhaustruct:optional
	Hydrated func(commit string)
}

// Supervise boots a workload's machine, and starts the workload in it.
type Supervise func(ctx context.Context, boot Boot) (Session, error)
