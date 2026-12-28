// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovidertest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// ownerOnly lets only the owner read, write, and run a file.
const ownerOnly = 0o700

// Writes calls Seen after each write, and keeps what was written.
type Writes struct {
	bytes.Buffer

	Seen func()
}

func (w *Writes) Write(data []byte) (int, error) {
	defer w.Seen()

	return w.Buffer.Write(data) //nolint:wrapcheck // A buffer doesn't fail.
}

// InstallSupervisor puts the supervisor from the assets beside the test's program,
// where a launch looks for it, until the test ends.
func InstallSupervisor(t *testing.T, assets string) {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // Signed supervisor from the operator's test assets.
	binary, err := os.ReadFile(filepath.Join(assets, "afakt-workload"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(filepath.Dir(exe), "afakt-workload")

	//nolint:gosec // The supervisor must be executable.
	err = os.WriteFile(path, binary, ownerOnly)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Remove(path) })
}

// BootKey returns the control key in the boot record of the only workload in the
// assets. Only the user may be able to read that record.
func BootKey(t *testing.T, assets string) []byte {
	t.Helper()

	records, err := filepath.Glob(filepath.Join(assets, "local", "*", "spec"))
	if err != nil || records == nil || len(records) != 1 {
		t.Errorf("expected one boot record: %v, %v", records, err)

		return nil
	}

	info, err := os.Stat(records[0])
	if err != nil || info == nil || info.Mode().Perm() != 0o600 {
		t.Errorf("boot record is not private: %v, %v", info, err)

		return nil
	}

	data, err := os.ReadFile(records[0])
	if err != nil {
		t.Fatal(err)
	}

	var record struct {
		Key []byte `json:"key"`
	}

	err = json.Unmarshal(data, &record)
	if err != nil || len(record.Key) != 32 {
		t.Fatalf("boot record has no control key: %d, %v", len(record.Key), err)
	}

	return record.Key
}
