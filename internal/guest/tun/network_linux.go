// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errGateway = errors.New("NAT lease has no gateway")

func ip(args ...string) error {
	//nolint:gosec // The subcommands and device names are fixed by PID 1.
	cmd := exec.CommandContext(context.Background(), "ip", args...)

	data, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ip %v: %s: %w", args, data, err)
	}

	return nil
}

// Setup leaves the NAT attachment down unless open egress was requested.
func Setup(mode workload.EgressMode) error {
	for _, args := range [][]string{
		{"link", "set", "lo", "up"},
		{"tuntap", "add", "dev", "tun0", "mode", "tun"},
		{"link", "set", "tun0", "up"},
	} {
		err := ip(args...)
		if err != nil {
			return err
		}
	}

	if mode != workload.EgressOpen {
		return nil
	}

	err := ip("link", "set", "eth0", "up")
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(
		context.Background(),
		"/bin/busybox",
		"udhcpc",
		"-nq",
		"-i",
		"eth0",
		"-s",
		"/sbin/afakt-guest-init",
	)

	err = cmd.Run()
	if err != nil {
		return fmt.Errorf("request DHCP lease: %w", err)
	}

	return nil
}

// Lease handles the udhcpc callback on the provider's NAT interface.
func Lease() error {
	if os.Args[1] != "bound" && os.Args[1] != "renew" {
		return nil
	}

	gateways := strings.Fields(os.Getenv("router"))
	if len(gateways) == 0 {
		return errGateway
	}

	err := ip("addr", "replace", os.Getenv("ip")+"/"+os.Getenv("mask"), "dev", "eth0")
	if err != nil {
		return err
	}

	err = ip("route", "replace", "default", "via", gateways[0])
	if err != nil {
		return err
	}

	const mode = 0o644

	dns := "nameserver " + strings.Join(strings.Fields(os.Getenv("dns")), "\nnameserver ") + "\n"

	//nolint:gosec // DHCP provides the content only. The file path is constant.
	err = os.WriteFile("/etc/resolv.conf", []byte(dns), mode)
	if err != nil {
		return fmt.Errorf("configure resolver: %w", err)
	}

	return nil
}
