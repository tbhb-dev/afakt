// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload //nolint:testpackage // Match the sentinel error.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/hypervisor/host"
)

// A mistyped or unsupported command must not fall through to supervising.
func TestRunRefusesUnknownCommand(t *testing.T) {
	t.Parallel()

	err := Run(t.Context(), []string{"no-such-command"})
	if !errors.Is(err, errCommand) {
		t.Fatalf("Run = %v; want %v", err, errCommand)
	}

	for name := range host.Commands() {
		if !strings.Contains(fmt.Sprint(err), name) {
			t.Errorf("Run = %v; want it to list %s", err, name)
		}
	}
}

func TestRunDispatchesCommand(t *testing.T) {
	t.Parallel()

	if _, ok := host.Commands()["launch-hypervisor"]; !ok {
		t.Skip("no launch-hypervisor command on this system")
	}

	err := Run(t.Context(), []string{"launch-hypervisor"})
	if err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Fatalf("Run(launch-hypervisor) = %v; want usage error", err)
	}
}

func TestRunRequiresLauncher(t *testing.T) {
	t.Parallel()

	err := Run(t.Context(), nil)
	if err == nil || !strings.Contains(err.Error(), "afakt-workload is missing") {
		t.Fatalf("Run(nil) = %v; want missing launcher error", err)
	}
}
