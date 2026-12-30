// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workeridentity_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
)

func TestReopen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	first, err := workeridentity.Open(t.Context(), dir)
	if err != nil || first == nil {
		t.Fatalf("first run: %v", err)

		return
	}

	next, err := workeridentity.Open(t.Context(), dir)
	if err != nil || next == nil {
		t.Fatalf("second run: %v", err)

		return
	}

	if first.ID == "" || first.ID != next.ID || first.Run != 1 || next.Run != 2 {
		t.Fatalf(
			"record reopened as %s run %d after %s run %d",
			next.ID,
			next.Run,
			first.ID,
			first.Run,
		)
	}
}

func TestRenew(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	identity, err := workeridentity.Open(t.Context(), dir)
	if err != nil || identity == nil {
		t.Fatalf("open: %v", err)

		return
	}

	old := identity.ID

	err = identity.Renew()
	if err != nil || identity.ID == old {
		t.Fatalf("renewed as %s run %d: %v", identity.ID, identity.Run, err)
	}

	fresh, err := workeridentity.Open(t.Context(), dir)
	if err != nil || fresh == nil {
		t.Fatalf("open after renewal: %v", err)

		return
	}

	if fresh.ID != identity.ID || fresh.Run != 2 {
		t.Fatalf(
			"fresh record reopened as %s run %d, want %s run 2",
			fresh.ID,
			fresh.Run,
			identity.ID,
		)
	}
}

func TestBrokenRecord(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "worker.json")
	data := []byte("{")

	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	identity, err := workeridentity.Open(t.Context(), dir)
	if err == nil || identity != nil {
		t.Fatalf("broken record: identity %t, err %v", identity != nil, err)
	}

	folder, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = folder.Close() }()

	stored, err := folder.ReadFile("worker.json")
	if err != nil || string(stored) != string(data) {
		t.Fatalf("broken record got replaced: %q, %v", stored, err)
	}
}
