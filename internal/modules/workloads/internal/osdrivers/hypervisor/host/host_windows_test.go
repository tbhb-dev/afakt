// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/hcs"
)

// The computer that runs this may lack Hyper-V, and then the check says so. Nothing
// here boots a VM.
func TestHyperV(t *testing.T) {
	t.Parallel()

	driver := host.New("", t.TempDir())
	if name := driver.Name(); name != "hcs" {
		t.Errorf("Name() = %q; want hcs", name)
	}

	err := driver.CheckHost(t.Context())
	if err != nil && !errors.Is(err, hcs.ErrUnavailable) {
		t.Errorf("CheckHost() = %v; want nil or %v", err, hcs.ErrUnavailable)
	}

	if level := host.IsolationLevel(); level != workloads.HyperVGroup {
		t.Errorf("IsolationLevel() = %q; want %q", level, workloads.HyperVGroup)
	}

	if len(host.Commands()) != 0 {
		t.Error("Commands() isn't empty on Windows")
	}
}

// A guest that writes without end takes 1 MiB of the host's disk, and an earlier
// VM's console in the same folder goes.
func TestConsoleLimit(t *testing.T) {
	t.Parallel()

	const limit = 1 << 20

	dir := t.TempDir()
	path := filepath.Join(dir, "console")

	err := os.WriteFile(path, []byte("earlier"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	driver, ok := host.New("", dir).(hcs.Driver)
	if !ok {
		t.Fatal("New() isn't hcs.Driver")
	}

	for range 3 {
		_, err = driver.Console.Write(make([]byte, limit/2))
		if err != nil {
			t.Fatal(err)
		}
	}

	info, err := os.Stat(path)
	if err != nil || info.Size() != limit {
		t.Fatalf("console: %v, %v; want %d bytes", info, err, limit)
	}
}

// Safety: a worker whose check of this computer failed takes no launch.
func TestTakesLaunches(t *testing.T) {
	t.Parallel()

	if !host.TakesLaunches(nil) {
		t.Error("TakesLaunches(nil) = false")
	}

	if host.TakesLaunches(os.ErrNotExist) {
		t.Error("TakesLaunches without a supervisor = true")
	}
}
