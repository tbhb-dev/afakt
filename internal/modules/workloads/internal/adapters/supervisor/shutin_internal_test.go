// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What the tests ask of the built proxy and of its stand-in, about the sandbox.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// verifyShutIn is the safety property that the built program applies its sandbox: it has one seccomp filter more than
// this process. Only Linux says so in procfs.
func verifyShutIn(t *testing.T, pid int) {
	t.Helper()

	filters := func(process string) int {
		status, err := fs.ReadFile(os.DirFS("/proc"), process+"/status")
		if err != nil {
			t.Fatal(err)
		}

		_, after, found := strings.Cut(string(status), "Seccomp_filters:")
		line, _, _ := strings.Cut(after, "\n")

		count, err := strconv.Atoi(strings.TrimSpace(line))
		if !found || err != nil {
			t.Fatal("procfs doesn't count the seccomp filters")
		}

		return count
	}

	_, err := os.Stat("/proc/self/status")
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if own, proxy := filters("self"), filters(strconv.Itoa(pid)); proxy <= own {
		t.Errorf("the proxy has %d seccomp filters, and this process %d", proxy, own)
	}
}

// inherited takes the supervisor's two connections. A stand-in that gives them to the module isn't shut in, so it can
// dial a site on loopback.
func inherited() (net.Conn, net.Conn, error) {
	guest, guestErr := sockets.Inherited(handover.GuestDescriptor, "guest")
	control, controlErr := sockets.Inherited(handover.ControlDescriptor, "supervisor")

	return guest, control, errors.Join(guestErr, controlErr)
}

type fixtureDialer struct{ address string }

// Dial is as [connections.Dialer] says.
func (d fixtureDialer) Dial(
	ctx context.Context,
	name string,
	port uint16,
) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if name != "api.github.com" || port != 443 {
		return nil, errFixtureSite
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, fmt.Errorf("dial the test site: %w", err)
	}

	if tcp, ok := conn.(*net.TCPConn); ok {
		return tcp, nil
	}

	_ = conn.Close()

	return nil, errFixtureConnection
}
