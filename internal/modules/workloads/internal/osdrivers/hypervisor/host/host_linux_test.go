// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host //nolint:testpackage // Check arm64 without an arm64 runner.

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor"
)

func TestPick(t *testing.T) {
	t.Parallel()

	driver := pick("arm64", "/bin/afakt-workload", t.TempDir())
	if _, ok := driver.(hypervisor.None); !ok {
		t.Fatalf("pick(arm64) = %T; want hypervisor.None", driver)
	}

	if got := pick("amd64", "/bin/afakt-workload", t.TempDir()).Name(); got != "cloud-hypervisor" {
		t.Errorf("pick(amd64).Name() = %q; want %q", got, "cloud-hypervisor")
	}
}

// Each architecture says for itself why it can't run a workload.
func TestCheckHost(t *testing.T) {
	t.Parallel()

	launcher := t.TempDir() + "/afakt-workload" // Nothing is beside it.

	for arch, want := range map[string]error{
		"arm64": hypervisor.ErrNone,
		"amd64": cloudhypervisor.ErrUnavailable,
	} {
		err := pick(arch, launcher, t.TempDir()).CheckHost(t.Context())
		if !errors.Is(err, want) {
			t.Errorf("pick(%s).CheckHost() = %v; want %v", arch, err, want)
		}
	}
}

func TestNewAndCommands(t *testing.T) {
	t.Parallel()

	if driver := New("/bin/afakt-workload", t.TempDir()); driver == nil {
		t.Fatal("New() = nil")
	}

	if len(Commands()) == 0 {
		t.Error("Commands() is empty on Linux")
	}
}

// Safety: a worker whose computer can't run a workload takes no launch.
func TestTakesLaunches(t *testing.T) {
	t.Parallel()

	if !TakesLaunches(nil) || TakesLaunches(hypervisor.ErrNone) {
		t.Error("TakesLaunches doesn't follow the check of the host")
	}
}
