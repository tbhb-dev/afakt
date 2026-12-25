// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"cmp"
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/guest/dns"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/runtime"
)

// resolvConf names the resolver of the guest's programs. /init creates it empty.
const resolvConf = "/etc/resolv.conf"

var errCutOff = errors.New("the setup of the network didn't finish")

// networkFirst is the workload's ContainerCreate behind the network. The first
// call sets that up, and the others wait for it. If it fails, each call gets the
// same error, and there's no container. ctx is the network's.
func (c Config) networkFirst(ctx context.Context, dial capture.DialFunc) func(
	context.Context, guestv1.ContainerCreateParams,
) (guestv1.ContainerCreateResult, error) {
	start := c.Network
	if start == nil {
		start = network
	}

	var once sync.Once

	failed := errCutOff // It stays if start panics.

	return func(
		call context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		once.Do(func() { failed = start(ctx, *cmp.Or(params.Names, new([]string)), dial) })

		if failed == nil {
			return c.Workload.ContainerCreate(call, params)
		}

		var none guestv1.ContainerCreateResult

		if _, known := errors.AsType[*hostconn.CallError](failed); known {
			return none, failed
		}

		return none, failure(guestv1.ErrorCodeInternal, "network_setup", failed)
	}
}

// tunnels opens connections through the host. After an error, the Conn is a
// plain nil, and not a nil Tunnel.
func tunnels(session *hostconn.Session) capture.DialFunc {
	return func(ctx context.Context, name string, port uint16) (capture.Conn, error) {
		tunnel, err := session.Dial(ctx, name, port)
		if err != nil {
			return nil, err //nolint:wrapcheck // It names the CONNECT.
		}

		return tunnel, nil
	}
}

// network is the guest's own network. Without lo, lookups over UDP time out, so
// process 1 brings it up before this. Nothing here can run a second time.
//
//coverage:ignore Needs root in a VM: it takes port 53, and changes the routes.
func network(ctx context.Context, names []string, dial capture.DialFunc) error {
	table, err := dns.NewTable(names)
	if err != nil {
		return failure(guestv1.ErrorCodeInternal, "network_names", err)
	}

	server, err := dns.Listen(ctx, dns.Address, table)
	if err != nil {
		return failure(guestv1.ErrorCodeInternal, "network_dns", err)
	}

	context.AfterFunc(ctx, server.Close)

	// In place, because a container mounts the file itself.
	const mode = 0o644

	line := "nameserver " + strings.TrimSuffix(dns.Address, ":53") + "\n"

	err = os.WriteFile(resolvConf, []byte(line), mode) //nolint:gosec // Programs read it.
	if err != nil {
		return failure(guestv1.ErrorCodeInternal, "network_resolver", err)
	}

	err = capture.Start(ctx, table, dial)
	if err != nil {
		return failure(guestv1.ErrorCodeInternal, "network_capture", err)
	}

	err = runtime.WriteNetworkStatement(names)
	if err != nil {
		return failure(guestv1.ErrorCodeInternal, "network_statement", err)
	}

	return nil
}
