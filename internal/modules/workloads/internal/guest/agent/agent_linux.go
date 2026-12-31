// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	httpguest "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/dns"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

const (
	// signInLimit is how long the guest tries to sign in. The host gives up after
	// the same time and started to count earlier, so it can say why.
	signInLimit = time.Minute
	retryDelay  = 100 * time.Millisecond
)

var errSignInTime = errors.New("the host didn't say hello in time")

// Config is what Run needs of the guest.
type Config struct {
	// Folder has the boot files, which Run reads. None is a secret, so they stay.
	Folder string
	// Dial opens a new connection to the host.
	Dial func(context.Context) (net.Conn, error)
	// Workload is fresh.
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

// Run signs in once, and serves the host's calls until the connection is over. It returns nil only after a
// successful save whose answer was sent. Either way, the caller powers the guest off: Run doesn't wait for
// processes or their streams.
func Run(ctx context.Context, config Config) error {
	trusted, err := guestcheck.Read(config.Folder)
	if err != nil {
		return err
	}

	serving, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	limit := time.AfterFunc(signInLimit, func() { cancel(errSignInTime) })
	defer limit.Stop()

	var heard atomic.Bool

	// The network outlasts the call that starts it.
	network, stop := context.WithCancel(ctx)
	defer stop()

	host := newGuest(network, config, func() {
		heard.Store(true)
		limit.Stop()
	})

	handler, err := httpguest.New(httpguest.Deps{Guest: host})
	if err != nil {
		return fmt.Errorf("serve the host: %w", err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return serve(serving, config.Dial, handler, trusted, mux, &heard)
}

// serve dials the host and serves on the connection. It dials again until the host has said hello, and then never,
// because the host takes one connection for each boot.
func serve(
	ctx context.Context,
	dial func(context.Context) (net.Conn, error),
	handler *httpguest.Handler,
	trusted guestcheck.Host,
	mux http.Handler,
	heard *atomic.Bool,
) error {
	for {
		conn, err := dial(ctx)
		if err == nil {
			err = handler.Serve(ctx, conn, trusted, mux)
			if err == nil || heard.Load() {
				return err
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("sign in: %w: %w", context.Cause(ctx), err)
		case <-time.After(retryDelay):
		}
	}
}

// guest does for the host what httpapi/guest asks.
type guest struct {
	*runtime.Workload
	*connections
	*dns.Relay // the programs' name lookups

	config   Config
	signedIn func()
	// start sets the network up, which lasts until Run returns.
	start func(names []string) error

	once   sync.Once
	failed error // of the network's setup
}

func newGuest(ctx context.Context, config Config, signedIn func()) *guest {
	made := new(guest)
	made.Workload, made.connections = config.Workload, newConnections()
	made.Relay = dns.NewRelay()
	made.config, made.signedIn = config, signedIn
	made.start = func(names []string) error {
		set := config.Network
		if set == nil {
			set = network
		}

		return set(ctx, names, made.dialer())
	}

	return made
}

// Hello hears that the host is there.
func (g *guest) Hello(context.Context) error {
	g.signedIn()

	return nil
}

// Health says how long the guest has been up.
func (*guest) Health(context.Context) (workloads.GuestHealth, error) {
	var uptime unix.Timespec

	// This clock starts with the kernel, and nobody sets it.
	err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &uptime)
	if err != nil {
		err = fmt.Errorf("read the uptime: %w", err)
	}

	// Nobody asks containerd yet.
	return workloads.GuestHealth{Uptime: time.Duration(uptime.Nano()), ContainerdReady: false}, err
}

// SetClock sets the guest's clock.
func (g *guest) SetClock(_ context.Context, now time.Time) error {
	err := g.config.SetClock(now)
	if err != nil {
		return failure(workloads.GuestInternal, "settimeofday_failed", err)
	}

	return nil
}

// Shutdown never waits for a process or its streams before Save ends them all:
// a program that doesn't read its input would hold it up.
func (g *guest) Shutdown(ctx context.Context, grace time.Duration) ([]string, error) {
	err := g.Stop(ctx)
	if err == nil {
		err = g.config.Save(grace)
	}

	if err != nil {
		return nil, failure(workloads.GuestInternal, "save_failed", err)
	}

	return []string{"workspace"}, nil
}

func failure(kind workloads.GuestErrorKind, reason string, err error) error {
	return &workloads.GuestError{Kind: kind, Reason: reason, Err: err}
}
