// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// One live supervisor, stood in for by a held owner lock, beside folders that a
// crash, a damaged record and a launch cut short leave behind.
//
//nolint:cyclop,funlen,gocognit // One state folder serves every case.
func TestStartBesideCrashedWorkloads(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var provider vmprovider.Provider

	provider.State = t.TempDir()
	worker := ownerWorker(store)
	launch := queueOwner(t, worker, "live")
	placeOwner(t, worker, launch)
	launch, err = worker.Workloads.ProvisionWorkload(ctx, launch.ID)
	requireOK(t, err)

	ids := map[string]string{"live": launch.WorkloadID, "crashed": "", "damaged": "", "cut": ""}
	for name, workloadID := range ids {
		if workloadID == "" {
			var blank execution.Workload

			record, err := store.SaveWorkload(ctx, blank)
			requireOK(t, err)

			workloadID, ids[name] = record.ID, record.ID
		}

		dir := provider.Folder(workloadID)
		requireOK(t, os.Mkdir(dir, 0o700))

		boot := `{"Managed":true,"Spec":{"Labels":{"afakt.workload":"` + workloadID + `"}}}`
		files := map[string]string{"spec": boot, "owner": "", "work": name}

		switch name {
		case "crashed":
			files["managed"] = ""
		case "damaged":
			files["spec"] = "{"
		case "cut":
			delete(files, "owner")
		}

		for file, data := range files {
			requireOK(t, os.WriteFile(filepath.Join(dir, file), []byte(data), 0o600))
		}
	}

	lock, err := os.Open(filepath.Join(provider.Folder(ids["live"]), "owner"))
	requireOK(t, err)

	defer func() { _ = lock.Close() }()

	requireOK(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))

	// A second start finds the same folders and marks nothing again.
	for range 2 {
		specs, stranded, err := provider.Running()
		requireOK(t, err)
		requireOK(t, adopt(ctx, worker.Workloads, provider.Folder, specs, stranded))

		if len(specs) != 1 || len(stranded) != 3 {
			t.Fatal("discovered", specs, stranded)
		}
	}

	for name, workloadID := range ids {
		record, err := store.Workload(ctx, workloadID)
		requireOK(t, err)

		data, err := os.ReadFile(filepath.Join(provider.Folder(workloadID), "work"))
		if err != nil || sha256.Sum256(data) != sha256.Sum256([]byte(name)) {
			t.Error("disk changed", name, err)
		}

		live := name == "live"
		if record.Lost == live || (record.Generation > 0) != live {
			t.Error(name, "recorded", record)
		}

		var spec workload.WorkloadSpec

		spec.Labels = map[string]string{"afakt.workload": workloadID}
		spec.Owner = workload.Owner{WorkloadID: workloadID, Generation: 1}

		if !live {
			_, err = provider.Launch(ctx, spec)
			if !errors.Is(err, workload.ErrStopped) {
				t.Error(name, "started again:", err)
			}
		}
	}

	provider.State = filepath.Join(provider.Folder(ids["cut"]), "work")

	_, _, err = provider.Running()
	if err == nil {
		t.Error("unreadable state folder accepted")
	}
}
