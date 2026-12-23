// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

//nolint:paralleltest // Sets the environment.
func TestAssetsFolder(t *testing.T) {
	for _, test := range []struct{ assets, state, home, want string }{
		{"/assets", "/state", "/h", "/assets"},
		{"", "/state", "/h", "/state/afakt/workloads"},
		{"", "relative", "/h", "/h/.local/state/afakt/workloads"},
		{"", "", "/h", "/h/.local/state/afakt/workloads"},
		{"", "", "", ""},
		{"", "", "relative", ""},
	} {
		t.Setenv("HOME", test.home)
		t.Setenv("AFAKT_VM_ASSETS", test.assets)
		t.Setenv("XDG_STATE_HOME", test.state)

		got, err := assetsFolder()
		if got != test.want || (err != nil) != (test.want == "") {
			t.Fatalf("%+v: %q, %v", test, got, err)
		}
	}
}

// prepare closes an open folder. 70 bytes of state folder fit the socket limit.
func TestPrepare(t *testing.T) {
	// The state folder is relative, so that its length doesn't depend on where
	// the test runs.
	t.Chdir(t.TempDir())

	var local vmprovider.Provider

	local.Assets, local.State = t.TempDir(), strings.Repeat("a", 70)
	//nolint:gosec // The folder starts open to others.
	err := errors.Join(os.Chmod(local.Assets, 0o755), prepare(local))
	info, statErr := os.Stat(local.Assets)
	state, stateErr := os.Stat(local.State)
	local.State += "a"

	deep := prepare(local)
	if errors.Join(err, statErr, stateErr) != nil || info == nil || info.Mode().Perm() != 0o700 ||
		state == nil || state.Mode().Perm() != 0o700 || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(info, state, err, statErr, stateErr, deep)
	}
}

func TestUnknownWorkload(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())

	err := (Workloads{}).Delete(t.Context(), "missing")
	if err == nil || !strings.Contains(err.Error(), `no such local workload "missing"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateRefusesCommand(t *testing.T) {
	t.Parallel()

	// JSON would alter the first, and the second doesn't fit in a guest request.
	for _, arg := range []string{"\xff", strings.Repeat("a", 32<<10)} {
		_, err := (Workloads{}).Create(t.Context(), []string{"echo", arg})
		if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), arg) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestCreateRefusesOption(t *testing.T) {
	t.Parallel()

	for _, first := range []string{"-x", "--", "-"} {
		_, err := (Workloads{}).Create(t.Context(), []string{first, "make"})
		if !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), "start with -") {
			t.Fatalf("%q: unexpected error: %v", first, err)
		}
	}

	// Only the first word goes to the shell's exec as a name or an option.
	err := checkCommand([]string{"printf", "-n", "--"})
	if err != nil {
		t.Fatal(err)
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

	workloadID, err := workloads.Create(ctx, nil)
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

// A folder without a lock is a lost workload, even with an exit record. No
// supervisor or helper is needed.
func TestLostWorkload(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())

	local, err := provider()
	if err != nil {
		t.Fatal(err)
	}

	dir := local.Folder("gone")

	err = errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"),
			[]byte(`{"Spec":{"Labels":{"afakt.workload":"gone"}}}`), 0o600),
		os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	var workloads Workloads

	_, err = workloads.Exec(t.Context(), "gone", []string{"true"}, nil, io.Discard, io.Discard)
	if !errors.Is(err, workload.ErrStopped) || !strings.Contains(err.Error(), "is lost") {
		t.Fatal(err)
	}

	_, statErr := os.Stat(dir)

	err = errors.Join(statErr, workloads.Delete(t.Context(), "gone"))
	_, statErr = os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal(err, statErr)
	}
}

// While a process holds the owner lock, delete keeps the folder and says to try
// again. An exclusive lock is a supervisor's, which has no socket while it boots.
func TestHeldLock(t *testing.T) {
	for name, test := range map[string]struct {
		mode    int
		booting bool
	}{
		"supervisor": {unix.LOCK_EX, true},
		"reader":     {unix.LOCK_SH, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("AFAKT_VM_ASSETS", t.TempDir())

			dir := heldFolder(t, test.mode)

			var workloads Workloads

			if test.booting {
				_, err := workloads.Exec(
					t.Context(), "held", []string{"ls"}, nil, io.Discard, io.Discard,
				)
				if !errors.Is(err, errBooting) {
					t.Fatalf("exec: %v", err)
				}
			}

			err := workloads.Delete(t.Context(), "held")
			_, statErr := os.Stat(dir)

			if statErr != nil || err == nil ||
				!strings.Contains(err.Error(), "run the command again") {
				t.Fatalf("delete: %v, %v", err, statErr)
			}
		})
	}
}

// heldFolder makes the folder of the workload "held" and locks it in mode.
func heldFolder(t *testing.T, mode int) string {
	t.Helper()

	local, err := provider()
	if err != nil {
		t.Fatal(err)
	}

	dir := local.Folder("held")
	record := `{"Key":"` + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))) +
		`","Spec":{"Labels":{"afakt.workload":"held"}}}`

	err = errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The owner lock is inside the test directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	err = unix.Flock(int(lock.Fd()), mode|unix.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}

	return dir
}
