// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/dns"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/osdrivers/linux/transparent"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/osdrivers/sockets"
)

// resolvConf names the resolver of the guest's programs. /init creates it empty.
const resolvConf = "/etc/resolv.conf"

var errCutOff = errors.New("the setup of the network didn't finish")

// CreateContainer makes the workload's container, behind the network.
func (g *guest) CreateContainer(
	ctx context.Context, params workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	err := g.online(params.Names)
	if err != nil {
		return workloads.GuestSecurity{}, err
	}

	return g.Workload.CreateContainer(ctx, params)
}

// online sets the network up with names. The first call does it, and the others wait for it. If it fails, each call
// gets the same error.
func (g *guest) online(names []string) error {
	g.once.Do(func() {
		g.failed = errCutOff // It stays if start panics.
		g.failed = g.start(names)
	})

	if g.failed == nil {
		return nil
	}

	if _, known := errors.AsType[*workloads.GuestError](g.failed); known {
		return g.failed
	}

	return failure(workloads.GuestInternal, "network_setup", g.failed)
}

// network is the guest's own network. Without lo, lookups over UDP time out, so
// process 1 brings it up before this. Nothing here can run a second time.
//
//coverage:ignore Needs root in a VM: it takes port 53, and changes the routes.
func network(ctx context.Context, names []string, dial capture.DialFunc) error {
	table, err := dns.NewTable(names)
	if err != nil {
		return failure(workloads.GuestInternal, "network_names", err)
	}

	packets, listener, err := sockets.ListenPair(ctx, dns.Address)
	if err != nil {
		return failure(workloads.GuestInternal, "network_dns", err)
	}

	server := dns.Serve(packets, listener, table)

	context.AfterFunc(ctx, server.Close)

	// In place, because a container mounts the file itself.
	const mode = 0o644

	line := "nameserver " + strings.TrimSuffix(dns.Address, ":53") + "\n"

	err = os.WriteFile(resolvConf, []byte(line), mode) //nolint:gosec // Programs read it.
	if err != nil {
		return failure(workloads.GuestInternal, "network_resolver", err)
	}

	address := fmt.Sprintf(":%d", capture.Port)

	ipv4, err := transparent.Listen(ctx, "tcp4", address)
	if err != nil {
		return failure(workloads.GuestInternal, "network_capture", err)
	}

	ipv6, err := transparent.Listen(ctx, "tcp6", address)
	if err != nil {
		_ = ipv4.Close()

		return failure(workloads.GuestInternal, "network_capture", err)
	}

	err = capture.Start(ctx, table, dial, ipv4, ipv6)
	if err != nil {
		_ = ipv4.Close()
		_ = ipv6.Close()

		return failure(workloads.GuestInternal, "network_capture", err)
	}

	return nil
}
