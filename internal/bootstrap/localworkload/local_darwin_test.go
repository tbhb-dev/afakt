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

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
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

func TestFolders(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("AFAKT_VM_ASSETS", "")
	t.Setenv("AFAKT_CONFIG", "")
	t.Setenv("AFAKT_NO_USER_CONFIG", "true")
	t.Chdir(t.TempDir())

	for _, key := range []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(key, "/ignored")
	}

	const support = "/h/Library/Application Support/dev.afakt"

	local, err := folders(t.Context())
	if err != nil || local.Assets != support+"/workloads" || local.State != support+"/state" ||
		local.Logs != "/h/Library/Logs/dev.afakt" || local.Cache != "/h/Library/Caches/dev.afakt" {
		t.Fatal(local, err)
	}

	checkLongHome(t, local.Sockets)

	t.Setenv("HOME", "relative")

	_, err = folders(t.Context())
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
}

func checkLongHome(t *testing.T, sockets string) {
	t.Helper()
	t.Setenv("HOME", "/Users/"+strings.Repeat("u", 31))
	t.Setenv("TMPDIR", "/ignored")

	long, err := folders(t.Context())
	if err != nil || sockets == "" || long.Sockets != sockets {
		t.Fatal(long, err)
	}

	err = long.CheckControlPath()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFolderOverrides(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(file, []byte("[storage]\nassets='/custom'"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("AFAKT_CONFIG", file)
	t.Setenv("AFAKT_VM_ASSETS", "")

	local, err := folders(t.Context())
	if err != nil || local.Assets != "/custom" || local.State != "/custom/local" {
		t.Fatal(local, err)
	}

	t.Setenv("AFAKT_VM_ASSETS", "/assets")

	local, err = folders(t.Context())
	if err != nil || local.Assets != "/assets" || local.State != "/assets/local" {
		t.Fatal(local, err)
	}
}

// prepare closes an open folder. 70 bytes of socket folder fit the socket limit.
func TestPrepare(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", "")

	var local vmprovider.Provider

	local.Assets, local.Cache, local.Logs = t.TempDir(), t.TempDir(), t.TempDir()
	local.Sockets = "/" + strings.Repeat("a", 69)

	err := local.CheckControlPath()

	local.State = local.Assets
	//nolint:gosec // The folder starts open to others.
	err = errors.Join(err, os.Chmod(local.Assets, 0o755), prepareFolders(local))
	info, statErr := os.Stat(local.Assets)
	local.Sockets = "/" + strings.Repeat("a", 70)

	deep := prepare(local)
	if errors.Join(err, statErr) != nil || info == nil || info.Mode().Perm() != 0o700 ||
		!errors.Is(deep, os.ErrInvalid) {
		t.Fatal(info, err, statErr, deep)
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
		ctx, workloadID, []string{"echo", "found"}, nil, &stdout, &stderr,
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
