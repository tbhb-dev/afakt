// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workeridentity_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
)

// The run stays in the worker's folder and only ever counts up, also from a file
// that has more than the run.
func TestReopen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	for _, want := range []int64{1, 2, 3} {
		identity, err := workeridentity.Open(t.Context(), dir)
		if err != nil || identity.Run != want {
			t.Fatalf("got %+v, %v, want run %d", identity, err, want)
		}
	}

	err := os.WriteFile(filepath.Join(dir, "worker.json"),
		[]byte(`{"id":"worker_01kc000000e008000000000004","run":7}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	identity, err := workeridentity.Open(t.Context(), dir)
	if err != nil || identity.Run != 8 {
		t.Fatalf("got %+v, %v, want run 8", identity, err)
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
