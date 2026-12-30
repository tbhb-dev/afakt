// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Root is the folder that the workload's container starts on. It has to hold the
// image before the container starts.
const Root = "/var/lib/image/rootfs"

// Workspace is the folder on the work disk that each container has as
// /workspace.
const Workspace = workloads.GuestWorkspacePath

const (
	socket      = "/run/containerd/containerd.sock"
	namespace   = "default"
	startLimit  = 15 * time.Second
	resizeLimit = 2 * time.Second
	eventPoll   = 10 * time.Millisecond
	startPoll   = 50 * time.Millisecond
	private     = 0o600
	user        = 1000
	// ownFolder holds what a container gets from afakt: its programs, and the
	// certificate of the workload's authority. The container has all of it,
	// read-only, so that nobody in it can move a part.
	ownFolder = "/usr/lib/afakt/container"
	// inWorkspace is where a container has Workspace.
	inWorkspace = "/workspace"
)

// Connect makes a client of the guest's containerd, for its one namespace.
func Connect() (*client.Client, error) {
	daemon, err := client.New(socket, client.WithDefaultNamespace(namespace))
	if err != nil {
		return nil, fmt.Errorf("connect to containerd: %w", err)
	}

	return daemon, nil
}

// Ready waits for containerd to listen.
func Ready() error {
	// ast-grep-ignore: fault-handling-003 -- It only waits for containerd to make its socket.
	for deadline := time.Now().Add(startLimit); ; time.Sleep(startPoll) {
		_, err := os.Stat(socket)
		if err == nil || time.Now().After(deadline) {
			return errors.Join(err)
		}
	}
}

// containerSpec is what every main container has: the image's files at root, the
// workload's folders, and the guest's network.
func containerSpec(root string) []oci.SpecOpts {
	bind := func(source, dest string) specs.Mount {
		return specs.Mount{
			Source: source, Destination: dest, Type: "bind", Options: []string{"rbind", "rw"},
			UIDMappings: nil, GIDMappings: nil,
		}
	}

	mounts := []specs.Mount{
		bind(Workspace, inWorkspace),
		bind("/work/result", "/result"),
		{
			Source: ownFolder, Destination: inContainer, Type: "bind",
			Options: []string{"rbind", "ro", "nosuid", "nodev"}, UIDMappings: nil, GIDMappings: nil,
		},
	}

	return []oci.SpecOpts{
		oci.WithDefaultSpec(), oci.WithDefaultUnixDevices, oci.WithRootFSPath(root),
		oci.WithDefaultPathEnv, // For an image that sets no PATH.
		oci.WithHostNamespace(specs.NetworkNamespace),
		oci.WithHostHostsFile, oci.WithHostResolvconf, oci.WithMounts(mounts),
		limitMemory,
	}
}

// begin starts a process that containerd has made, and opens its handle. The
// exited channel gets its exit status, also after ctx has ended. After an error,
// the process has ended, or the error is errLingers too.
//
// The start itself runs to its end, and ctx only counts before and after it.
// Cut off, it could still launch the process after the kill.
//
//nolint:wrapcheck // Both callers identify the process that could not start.
func begin(ctx context.Context, task *running, size *workloads.GuestSize) (err error) {
	lasting := context.WithoutCancel(ctx)
	waiting, stop := context.WithCancel(lasting)

	defer func() {
		if err != nil {
			// containerd ends only the first process of a command.
			_ = task.signal(syscall.SIGKILL, unix.PIDFD_SIGNAL_PROCESS_GROUP)

			lingers := kill(waiting, task.Process)
			if lingers != nil {
				err = fmt.Errorf("%w; %w: %w", err, errLingers, lingers)
			}

			stop() // A process that never ran has no end to wait for.
		}
	}()

	task.exited, err = task.Wait(waiting)

	err = cmp.Or(err, ctx.Err())
	if err == nil && size != nil {
		err = resize(ctx, task.Process, size)
	}

	err = cmp.Or(err, ctx.Err())
	if err == nil {
		err = cmp.Or(task.Start(lasting), ctx.Err())
	}

	// Also after an error, so that a process which can't be ended gets signals.
	opened := task.open()

	return cmp.Or(err, opened)
}

// resize sets the initial terminal size of a created process before it starts.
func resize(ctx context.Context, process client.Process, size *workloads.GuestSize) error {
	limited, cancel := context.WithTimeout(ctx, resizeLimit)
	defer cancel()

	err := process.Resize(limited, uint32(size.Width), uint32(size.Height))
	if err != nil {
		return fmt.Errorf("resize the terminal: %w", err)
	}

	return nil
}

// kill ends a process whose start failed, and waits for its end. It can be
// repeated. After an error, the process may still run. containerd's own
// WithProcessKill hides that the wait failed.
//
//nolint:wrapcheck // The callers say what failed.
func kill(ctx context.Context, process client.Process) error {
	if process.Pid() == 0 { // It never ran, and the signal would go to another process.
		return nil
	}

	exited, err := process.Wait(ctx)
	if err != nil {
		return err
	}

	err = process.Kill(ctx, syscall.SIGKILL, client.WithKillAll)
	ended := errdefs.IsNotFound(err)

	if err != nil && !ended {
		return err
	}

	status := <-exited

	if ended { // The wait finds nothing either if the process is deleted already.
		return ctx.Err()
	}

	return status.Error()
}

// endInput tells containerd that the input has ended, because its shim holds the
// pipe to the process open.
type endInput struct {
	io.Reader

	end func()
}

// WriteTo makes the whole copy for cio, and tells containerd only of an end that
// the host sent. The empty write adds nothing to the input, but waits until the
// shim has opened the pipe. If both of its writers close before that, the shim
// waits forever.
func (input endInput) WriteTo(pipe io.Writer) (int64, error) {
	count, err := io.Copy(pipe, input.Reader)
	if err == nil {
		_, err = pipe.Write([]byte{})
	}

	if err == nil {
		input.end()
	}

	return count, err
}
