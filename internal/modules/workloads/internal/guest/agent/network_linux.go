// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"os"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/dns"
)

// resolvConf names the resolver of the guest's programs. /init creates it empty.
const resolvConf = "/etc/resolv.conf"

var errCutOff = errors.New("the setup of the network didn't finish")

// CreateContainer makes the workload's container, behind the network. The first call sets that up, and the others
// wait for it. If it fails, each call gets the same error, and there's no container.
func (g *guest) CreateContainer(
	ctx context.Context, params workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	g.once.Do(func() {
		start := g.config.Network
		if start == nil {
			start = network
		}

		g.failed = errCutOff // It stays if start panics.
		g.failed = start(g.network, params.Names, g.Dial)
	})

	if g.failed == nil {
		return g.Workload.CreateContainer(ctx, params)
	}

	if _, known := errors.AsType[*workloads.GuestError](g.failed); known {
		return workloads.GuestSecurity{}, g.failed
	}

	return workloads.GuestSecurity{}, failure(workloads.GuestInternal, "network_setup", g.failed)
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

	server, err := dns.Listen(ctx, dns.Address, table)
	if err != nil {
		return failure(workloads.GuestInternal, "network_dns", err)
	}

	context.AfterFunc(ctx, server.Close)

	// In place, because a container mounts the file itself.
	const mode = 0o644

	line := "nameserver " + strings.TrimSuffix(dns.Address, ":53") + "\n"

	err = os.WriteFile(resolvConf, []byte(line), mode) //nolint:gosec // Programs read it.
	if err != nil {
		return failure(workloads.GuestInternal, "network_resolver", err)
	}

	err = capture.Start(ctx, table, dial)
	if err != nil {
		return failure(workloads.GuestInternal, "network_capture", err)
	}

	return nil
}
