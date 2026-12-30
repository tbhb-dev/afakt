// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"

	_ "embed"
)

//go:embed rules.nft
var rules string

// The connections of the guest's programs start from afakt0's addresses, which
// are outside the ranges that names get.
const (
	address4  = "100.126.0.1/32"
	address6  = "fd61:6661:6b74:1::1/128"
	portRange = "/proc/sys/net/ipv4/ip_local_port_range"
)

// Start makes afakt0, loads the capture rules and serves the captured
// connections on listeners until ctx ends. It needs to run once in the guest,
// as root, before any workload program starts.
func Start(ctx context.Context, names Names, dial DialFunc, listeners ...net.Listener) error {
	err := setup(ctx)
	if err != nil {
		return err
	}

	// Once, so that IPv4 and IPv6 share the limits.
	dial = Limit(dial)

	for _, listener := range listeners {
		go Serve(ctx, listener, names, dial)
	}

	return nil
}

func setup(ctx context.Context) error {
	for _, command := range []string{
		"ip link set lo up",
		"ip link add afakt0 type dummy",
		"ip link set afakt0 up",
		"ip address add " + address4 + " dev afakt0",
		"ip address add " + address6 + " dev afakt0 nodad",
		"ip -4 route add default dev afakt0",
		"ip -6 route add default dev afakt0",
		"ip -4 rule add fwmark 91 lookup 91",
		"ip -6 rule add fwmark 91 lookup 91",
		"ip -4 route add local default dev lo table 91",
		"ip -6 route add local default dev lo table 91",
	} {
		err := run(ctx, "", command)
		if err != nil {
			return err
		}
	}

	err := run(ctx, rules, "nft -f -")
	if err != nil {
		return err
	}

	// The ports that Landlock will grant to a program that listens on port 0.
	const mode = 0o600

	err = os.WriteFile(portRange, []byte("60000 61023"), mode)
	if err != nil {
		return fmt.Errorf("set the local port range: %w", err)
	}

	return nil
}

func run(ctx context.Context, stdin, command string) error {
	args := strings.Fields(command)
	//nolint:gosec // setup has every command as a constant.
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(stdin)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s: %w", command, output, err)
	}

	return nil
}
