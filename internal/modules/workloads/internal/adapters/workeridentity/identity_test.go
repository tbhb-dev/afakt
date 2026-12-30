// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workeridentity_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
)

func TestOpenAndRenew(t *testing.T) {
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
		t.Fatalf("record reopened as %s run %d after %s run %d", next.ID, next.Run, first.ID, first.Run)
	}

	if err := next.Renew(); err != nil || next.ID == first.ID || next.Run != 1 {
		t.Fatalf("renewed as %s run %d: %v", next.ID, next.Run, err)
	}

	fresh, err := workeridentity.Open(t.Context(), dir)
	if err != nil || fresh == nil {
		t.Fatalf("open after renewal: %v", err)

		return
	}

	if fresh.ID != next.ID || fresh.Run != 2 {
		t.Fatalf("fresh record reopened as %s run %d, want %s run 2", fresh.ID, fresh.Run, next.ID)
	}
}

func TestBrokenRecord(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "worker.json")
	data := []byte("{")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	identity, err := workeridentity.Open(t.Context(), dir)
	if err == nil || identity != nil {
		t.Fatalf("broken record: identity %t, err %v", identity != nil, err)
	}

	stored, err := os.ReadFile(path)
	if err != nil || string(stored) != string(data) {
		t.Fatalf("broken record got replaced: %q, %v", stored, err)
	}
}
