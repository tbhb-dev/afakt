// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise private supervisor state.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSupervisorLog(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")

	for _, message := range []string{"first\n", "second\n"} {
		log, err := handle.openSupervisorLog()
		if err != nil {
			t.Fatal(err)
		}

		_, err = log.WriteString(message)
		closeErr := log.Close()

		if err != nil || closeErr != nil {
			t.Fatal(errors.Join(err, closeErr))
		}
	}

	path := filepath.Join(handle.dir, "supervisor.log")
	//nolint:gosec // The path is inside the test temporary directory.
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first\nsecond\n" {
		t.Fatalf("supervisor log: %q, %v", data, err)
	}

	info, err := os.Stat(path)
	if err != nil || info == nil || info.Mode().Perm() != privateFile {
		t.Fatalf("log permissions: %v, %v", info, err)
	}
}

func TestSupervisorLogRefusesSymlink(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")
	target := filepath.Join(t.TempDir(), "target")

	err := os.WriteFile(target, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(target, filepath.Join(handle.dir, "supervisor.log"))
	if err != nil {
		t.Fatal(err)
	}

	log, err := handle.openSupervisorLog()
	if log != nil {
		_ = log.Close()
	}

	if !errors.Is(err, unix.ELOOP) {
		t.Fatalf("expected symlink refusal, got %v", err)
	}
}

func TestRunningUnmanaged(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()
	liveRecord(t, provider.State, "local", false)
	liveRecord(t, provider.State, "worker", true)

	all, _, err := provider.Running()
	if err != nil || len(all) != 2 {
		t.Fatalf("running workloads: %v, %v", all, err)
	}

	local, err := provider.RunningUnmanaged()
	if err != nil || len(local) != 1 || local[0].Labels["afakt.workload"] != "local" {
		t.Fatalf("unmanaged workloads: %v, %v", local, err)
	}
}

func liveRecord(t *testing.T, state, workloadID string, managed bool) {
	t.Helper()

	dir := filepath.Join(state, workloadID)

	err := os.Mkdir(dir, privateDir)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The owner lock is inside the test temporary directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}

	var record boot

	record.Managed = managed
	record.Spec.Labels = map[string]string{"afakt.workload": workloadID}

	if managed {
		record.Spec.Owner.WorkloadID = workloadID
		record.Spec.Owner.Generation = 1
	}

	//nolint:musttag // Use the same private launch schema as the supervisor.
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(dir, "spec"), data, privateFile)
	if err != nil {
		t.Fatal(err)
	}
}
