// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"io"
	"time"
)

// The operations of a workload's guest work on these types.

// GuestHealth is what the guest says about itself.
type GuestHealth struct {
	Uptime          time.Duration
	ContainerdReady bool
}

const (
	// GuestCACertificatePath is where a container finds the certificate of the workload's own authority.
	GuestCACertificatePath = "/.afakt/ca/afakt.pem"
	// GuestCABundlePath is the image's system CA bundle with the workload's authority appended.
	GuestCABundlePath = "/.afakt/ca/bundle.pem"
	// GuestWorkspacePath is the folder on the guest's work disk that each container has as /workspace.
	GuestWorkspacePath = "/work/workspace"
	// GuestBootFolder is where the guest's /init puts the files that the host adds to the initramfs of one boot. It's
	// in memory.
	GuestBootFolder = "/run/afakt-next/guestconn"
	// GuestTasksFolder is on the guest's scratch disk, for the output of processes.
	GuestTasksFolder = "/run/tasks"
)

// GuestLandlock names a set of file rules. It's empty for a task without any.
type GuestLandlock string

// GuestSecurity holds the limits on a container's main process and on its commands.
type GuestSecurity struct {
	Main, Exec GuestLandlock
}

// GuestContainer is a container to create, with each setting resolved by the host.
type GuestContainer struct {
	Name, Disk, Digest string
	// Names get addresses before the container starts, also those of afakt's own services, which the guest
	// otherwise doesn't know.
	Names         []string
	Hold          bool
	Args          []string
	WorkingDir    string
	ImageEnv, Env []string
	User          string
	TTY, Stdin    bool
	Security      GuestSecurity
	CACertificate string
}

// GuestSize is the size of a terminal.
type GuestSize struct{ Width, Height uint16 }

// GuestStart starts a created container. TaskID and Size are for its main process, which a held container hasn't.
// With a TaskID, the guest records the process's output, which the host then has to read.
type GuestStart struct {
	Container, TaskID string
	Size              *GuestSize
}

// GuestCommand is a command to start in a running container.
type GuestCommand struct {
	ID, Container string
	Args, Env     []string
	Dir           string
	TTY           bool
	Size          *GuestSize
}

// GuestSignal is a signal's name, without SIG.
type GuestSignal string

// GuestExit is how a task ended. A nil code means that nobody knows.
type GuestExit struct {
	Code *int
}

// GuestContainerExit is how a container's first process ended. Reason is exited, oom_killed or lost, and a lost one
// has no code.
type GuestContainerExit struct {
	Reason            string
	Code              *int
	Started, Finished time.Time
}

// GuestExitWaiter waits for a container's first process to end. The wait respects ctx.
type GuestExitWaiter func(ctx context.Context) (GuestContainerExit, error)

// GuestStream is one of a task's two outputs.
type GuestStream int

// The outputs of a task.
const (
	GuestStdout GuestStream = iota + 1
	GuestStderr
)

// GuestOutput reads a task's output from one position on. It has one caller at a time, who closes it.
type GuestOutput interface {
	// Missed is how much output from the asked position is gone.
	Missed() uint64
	// Read waits for output, and returns io.EOF, unwrapped, once all of it has been read. Any other error
	// means that output is lost. The wait respects ctx.
	Read(ctx context.Context, data []byte) (GuestStream, int, error)
	// Close leaves the task alone.
	Close()
}

// GuestProcess is a started command, or the main process of a container.
type GuestProcess interface {
	// ExitCode gives the recorded exit code, even after the exit. A code is 0 to 255, and a nil one means
	// that it's lost. The wait respects ctx.
	ExitCode(ctx context.Context) (*int, error)
	// Write passes on input, and waits for a process that reads slowly. It fails once the process has ended,
	// also while it waits.
	Write(input []byte) (int, error)
	// CloseWrite ends the input. It has no effect on a terminal, or if the input has ended already.
	CloseWrite() error
	// Resize sets the size of the terminal. It has no effect without one.
	Resize(ctx context.Context, width, height uint32) error
}

// GuestTask is a task with a reader of its output. Output is nil for a caller that asked for none.
type GuestTask struct {
	Process GuestProcess
	Output  GuestOutput
}

// GuestInputWatcher is a GuestProcess that has to hear when a host's stream of input has ended, which by itself
// doesn't end the input.
type GuestInputWatcher interface{ InputEnded() }

// GuestConnection is a connection that a program of the guest has made to Name, a host name or an IP address. The
// guest gives out the ID.
type GuestConnection struct {
	ID, Name string
	Port     uint16
}

// GuestLink is the host's end of one connection of a program. Both of its ends unblock once the connection is closed.
type GuestLink struct {
	// Sent gives what the program sends, and io.EOF, unwrapped, once the program has ended its sending side.
	Sent io.Reader
	// Received takes what the program receives, and its Close ends that.
	Received io.WriteCloser
	// Done closes once the connection has ended.
	Done <-chan struct{}
}

// GuestCheckout is a commit to check out of a Git bundle of Size bytes. Format is sha1 or sha256.
type GuestCheckout struct {
	ID, Format, Commit string
	Size               int64
}

// GuestHydration is what the workspace gets before the first container, and
// whose it is.
type GuestHydration struct {
	// UID and GID are those of the main process.
	UID, GID int
	// Names are those of the container, which the network starts with.
	Names []string
	// Git is the repository to clone. Nil leaves the workspace empty.
	Git *JobGit
}

// GuestDiff says what a patch of the workspace doesn't have.
type GuestDiff struct {
	NestedRepositories []string
	IgnoredNewFiles    int
}

// GuestErrorKind is what a caller can act on in a failure of the guest.
type GuestErrorKind int

// The kinds of failure. GuestInternal is the zero value.
const (
	GuestInternal GuestErrorKind = iota
	GuestInvalid
	GuestNotFound
	GuestAlreadyExists
	GuestFailedPrecondition
	GuestResourceExhausted
	GuestDeadlineExceeded
	GuestUnavailable
	GuestCanceled
)

// GuestError is a failure of one of the guest's operations, with what the host is to act on. Reason is a stable name
// for the cause. Any other error reaches the host as an internal one.
type GuestError struct {
	Kind   GuestErrorKind
	Reason string
	Err    error
}

func (e *GuestError) Error() string { return e.Err.Error() }

// Unwrap returns the cause.
func (e *GuestError) Unwrap() error { return e.Err }
