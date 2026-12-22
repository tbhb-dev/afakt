// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestMatches(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{workloadLabel: "example"}
	if !matches(spec, "example") {
		t.Fatal("local workload did not match")
	}

	if matches(spec, "missing") {
		t.Fatal("unrelated workload matched")
	}

	spec.Owner = workload.Owner{WorkloadID: "example", Generation: 1}
	if matches(spec, "example") {
		t.Fatal("managed workload matched")
	}
}

func TestAssetsFolder(t *testing.T) {
	for _, test := range []struct{ assets, state, want string }{
		{"/assets", "/state", "/assets"},
		{"", "/state", "/state/afakt/workloads"},
		{"", "relative", "/home/me/.local/state/afakt/workloads"},
		{"", "", "/home/me/.local/state/afakt/workloads"},
	} {
		t.Setenv("HOME", "/home/me")
		t.Setenv("AFAKT_VM_ASSETS", test.assets)
		t.Setenv("XDG_STATE_HOME", test.state)

		got, err := assetsFolder()
		if err != nil || got != test.want {
			t.Fatalf("%+v: %q, %v", test, got, err)
		}
	}
}

func TestDeepStateFolder(t *testing.T) {
	state := filepath.Join(t.TempDir(), strings.Repeat("deep", 20))
	t.Setenv("AFAKT_VM_ASSETS", "")
	t.Setenv("XDG_STATE_HOME", state)

	_, err := (Workloads{}).Create(t.Context())
	if err == nil || !strings.Contains(err.Error(), "is too deep") {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = os.Stat(state)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("made a folder that cannot work: %v", err)
	}
}

func TestUnknownWorkload(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())

	err := (Workloads{}).Delete(t.Context(), "missing")
	if err == nil || !strings.Contains(err.Error(), `no such local workload "missing"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestLocalControlKey boots a real guest. Exec and Delete each find the live
// supervisor again and must recover its control key from the boot record.
func TestLocalControlKey(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv("AFAKT_VM_ASSETS", assets)
	installSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	var workloads Workloads

	workloadID, err := workloads.Create(ctx)
	if err != nil {
		t.Fatal(err)
	}

	deleted := false

	defer func() {
		if !deleted {
			_ = workloads.Delete(context.Background(), workloadID)
		}
	}()

	key := bootKey(t, assets)

	requireExec(ctx, t, workloadID)

	if !bytes.Equal(key, bootKey(t, assets)) {
		t.Fatal("finding the workload changed its control key")
	}

	err = workloads.Delete(ctx, workloadID)
	if err != nil {
		t.Fatal(err)
	}

	deleted = true

	left, err := os.ReadDir(filepath.Join(assets, "local"))
	if err != nil || len(left) != 0 {
		t.Fatalf("leftover state: %v, %v", left, err)
	}

	t.Log("created", workloadID, "found it twice with its", len(key), "byte key, deleted it")
}

func requireExec(ctx context.Context, t *testing.T, workloadID string) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	code, err := (Workloads{}).Exec(
		ctx, workloadID, []string{"echo", "found"}, &stdout, &stderr,
	)
	if err != nil || code != 0 || stdout.String() != "found\n" {
		t.Fatalf("exec: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}
}

// The lifecycle runs the supervisor that sits beside the current executable.
func installSupervisor(t *testing.T, assets string) {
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
	err = os.WriteFile(path, binary, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Remove(path) })
}

func bootKey(t *testing.T, assets string) []byte {
	t.Helper()

	records, err := filepath.Glob(filepath.Join(assets, "local", "*", "spec"))
	if err != nil || records == nil || len(records) != 1 {
		t.Errorf("expected one boot record: %v, %v", records, err)

		return nil
	}

	//nolint:gosec // The record is inside the test asset directory.
	info, err := os.Stat(records[0])
	if err != nil || info == nil || info.Mode().Perm() != 0o600 {
		t.Errorf("boot record is not private: %v, %v", info, err)

		return nil
	}

	//nolint:gosec // The record is inside the test asset directory.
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
