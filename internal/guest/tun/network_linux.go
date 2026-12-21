// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tun

import (
	"context"
	"fmt"
	"os/exec"
)

func ip(args ...string) error {
	//nolint:gosec // The subcommands and device names are fixed by PID 1.
	cmd := exec.CommandContext(context.Background(), "ip", args...)

	data, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ip %v: %s: %w", args, data, err)
	}

	return nil
}

// Setup brings up loopback and the guest tunnel.
func Setup() error {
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

	return nil
}
