// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktguest

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/mdlayher/vsock"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
)

const (
	hostCID = 2
	// The host's vsock port for this program, which isn't that of the present guest.
	hostPort = 29174
	scratch  = "/tmp" // On the scratch disk. No container has it.
)

// Module runs the guest program.
type Module struct{}

// Run signs the guest in to its host and serves it until the connection is over. It needs what afakt-guest-init
// has set up, and root.
func (Module) Run(ctx context.Context) error {
	container := &runtime.Workload{
		Daemon: nil, Root: runtime.Root, Prepare: nil, Logs: workloads.GuestTasksFolder,
		Workspace: runtime.Workspace,
	}
	container.Prepare = func(disk string) error {
		_, err := entrypoint.CheckLandlock()
		if err != nil {
			return err
		}

		err = errors.Join(runtime.Ready(), agent.MountImage(disk))
		if err == nil {
			container.Daemon, err = runtime.Connect()
		}

		return err
	}

	return agent.Run(ctx, agent.Config{
		Folder: workloads.GuestBootFolder, Workload: container, Scratch: scratch,
		Save: func(grace time.Duration) error { return agent.Seal(grace, container.Held()) },
		Dial: func(ctx context.Context) (net.Conn, error) {
			return vsock.DialContext(ctx, hostCID, hostPort, nil)
		},
		SetClock: func(now time.Time) error {
			return unix.Settimeofday(new(unix.NsecToTimeval(now.UnixNano())))
		},
		Network: nil, // The guest's own network.
	})
}
