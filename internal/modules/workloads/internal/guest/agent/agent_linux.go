// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// signInLimit is how long the guest tries to sign in. The host gives up after
// the same time and started to count earlier, so it can say why.
const signInLimit = time.Minute

// Config is what Run needs of the guest.
type Config struct {
	// Folder is in memory, and has the folder of the boot files in it.
	Folder string
	// Dial opens a new connection to the host.
	Dial func(context.Context) (net.Conn, error)
	// Workload is fresh. Run sets its Exited and Serve.
	Workload *runtime.Workload
	// Scratch is a folder for temporary files that no container has.
	Scratch  string
	SetClock func(time.Time) error
	// Save ends all containers after grace, and saves the workspace's disk.
	// Nothing starts anymore when Run calls it, but what has started can still
	// run, also what a canceled start left behind.
	Save func(grace time.Duration) error
	// Network gives programs the names, and sends their connections to dial. It
	// runs once, before the container is made, and lasts until ctx ends. Nil is
	// the guest's own network, which needs lo to be up already. Tests set it,
	// because that one needs root.
	Network func(ctx context.Context, names []string, dial capture.DialFunc) error
}

// Run signs in once, and serves the host's calls until the session is over. It
// returns nil only after a successful save whose reply was sent. Either way, the
// caller powers the guest off: Run doesn't wait for processes or their streams.
func Run(ctx context.Context, config Config) error {
	guest, err := shared.ReadGuest(filepath.Join(config.Folder, shared.BootFolder))
	if err != nil {
		return err
	}

	limited, cancel := context.WithTimeout(ctx, signInLimit)
	defer cancel()

	session, err := hostconn.Connect(limited, hostconn.Config{
		Guest: guest, Dial: config.Dial,
		SequenceFile: filepath.Join(config.Folder, "sequence"),
	})
	if err != nil {
		return fmt.Errorf("sign in: %w", err)
	}

	workload := config.Workload
	workload.Serve = func(id string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error {
		return session.ServeExec(ctx, id, tunnel, task)
	}
	workload.Exited = func(params guestv1.ContainerExitedParams) { report(session, params) }

	// The network outlasts the call that starts it. Nothing here waits for the
	// connections that it has captured.
	network, stop := context.WithCancel(ctx)
	defer stop()

	return session.Serve(ctx, hostconn.Calls{
		Health: health, SyncClock: config.syncClock,
		ContainerCreate: config.networkFirst(network, tunnels(session)),
		ContainerStart:  workload.ContainerStart, WorkspaceCheckout: workload.WorkspaceCheckout,
		Exec: workload.Exec, Signal: workload.Signal, Shutdown: config.shutdown,
		WorkspaceDiff: config.workspaceDiff(session),
		Attach:        nil, // Each process gets its streams when it starts.
		Canceled:      workload.Cancel,
	})
}

// report tells the host that process 1 has ended. If that can't be sent, the
// session is over, and the workload with it.
func report(session *hostconn.Session, params guestv1.ContainerExitedParams) {
	body, _ := json.Marshal(params) //nolint:errchkjson // Its texts are the host's own.
	//nolint:errchkjson // And so is this.
	message, _ := json.Marshal(guestv1.Notification{
		Jsonrpc: guestv1.VersionN20, Method: "container.exited", Params: body,
	})
	_ = session.Send(message)
}

func health(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error) {
	var uptime unix.Timespec

	// This clock starts with the kernel, and nobody sets it.
	err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &uptime)
	if err != nil {
		err = fmt.Errorf("read the uptime: %w", err)
	}

	//nolint:exhaustruct_v5 // Nobody asks containerd yet.
	return guestv1.HealthResult{UptimeMs: int(time.Duration(uptime.Nano()).Milliseconds())}, err
}

func (c Config) syncClock(
	_ context.Context, params guestv1.SyncClockParams,
) (guestv1.SyncClockResult, error) {
	var result guestv1.SyncClockResult

	now, err := time.Parse(time.RFC3339, params.Now) // It takes fractions of a second too.
	if err != nil {
		return result, failure(guestv1.ErrorCodeInvalidParams, "invalid_params", err)
	}

	err = c.SetClock(now)
	if err != nil {
		return result, failure(guestv1.ErrorCodeInternal, "settimeofday_failed", err)
	}

	return result, nil
}

// shutdown never waits for a process or its streams before Save ends them all:
// a program that doesn't read its input would hold it up.
func (c Config) shutdown(
	ctx context.Context, params guestv1.ShutdownParams,
) (guestv1.ShutdownResult, error) {
	var result guestv1.ShutdownResult

	err := c.Workload.Stop(ctx)
	if err == nil {
		err = c.Save(time.Duration(*cmp.Or(params.GraceMs, new(int))) * time.Millisecond)
	}

	if err != nil {
		return result, failure(guestv1.ErrorCodeInternal, "save_failed", err)
	}

	result.Saved = []guestv1.SavedDisk{guestv1.SavedDiskWorkspace}

	return result, nil
}

func failure(code guestv1.ErrorCode, reason string, err error) error {
	return &hostconn.CallError{Code: code, Reason: reason, Err: err}
}
