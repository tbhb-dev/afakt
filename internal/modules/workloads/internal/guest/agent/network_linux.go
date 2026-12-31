// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// CreateContainer makes the workload's container, behind the network. The first call sets that up, and the others
// wait for it. If it fails, each call gets the same error, and there's no container.
func (g *guest) CreateContainer(
	ctx context.Context, params workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	g.once.Do(func() {
		g.failed = errCutOff // It stays if start panics.
		g.failed = g.start(params.Names)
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
func network(
	ctx context.Context, names []string, ask dns.Ask, dial capture.DialFunc,
) error {
	table, err := dns.NewTable(names)
	if err != nil {
		return failure(workloads.GuestInternal, "network_names", err)
	}

	packets, listener, err := sockets.ListenPair(ctx, dns.Address)
	if err != nil {
		return failure(workloads.GuestInternal, "network_dns", err)
	}

	server := dns.Serve(packets, listener, table, ask)

	context.AfterFunc(ctx, server.Close)

	err = setResolver(resolvConf, "nameserver "+strings.TrimSuffix(dns.Address, ":53")+"\n")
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

// setResolver writes the line that names the resolver of the guest's programs into the file at path, which has to
// be there: /init makes it. It writes in place, because a container mounts the file itself.
func setResolver(path, line string) error {
	// Without a mode, because the file keeps the one that it has.
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return fmt.Errorf("open the resolver's file: %w", err)
	}

	_, err = file.WriteString(line)

	return errors.Join(err, file.Close())
}
