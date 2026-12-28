// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host //nolint:testpackage // Check arm64 without an arm64 runner.

import (
	"testing"

	"go.tbhb.dev/afakt/internal/driver/hypervisor"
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

func TestNewAndCommands(t *testing.T) {
	t.Parallel()

	if driver := New("/bin/afakt-workload", t.TempDir()); driver == nil {
		t.Fatal("New() = nil")
	}

	if len(Commands()) == 0 {
		t.Error("Commands() is empty on Linux")
	}
}
