// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package server

import (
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

//nolint:cyclop,funlen,gocognit,goconst // One state folder serves every case.
func TestStartBesideCrashedWorkloads(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var (
		provider vmprovider.Provider
		blank    execution.Workload
		spec     workload.WorkloadSpec
	)

	provider.State = t.TempDir()
	worker := ownerWorker(store)
	launch := queueOwner(t, worker, "live")
	placeOwner(t, worker, launch)
	launch, err = worker.Workloads.ProvisionWorkload(ctx, launch.ID)
	requireOK(t, err)

	ids := map[string]string{"live": launch.WorkloadID}

	for _, name := range []string{"live", "crashed", "damaged", "cut", "unread"} {
		if name != "live" {
			record, err := store.SaveWorkload(ctx, blank)
			requireOK(t, err)

			ids[name] = record.ID
		}

		dir := provider.Folder(ids[name])
		requireOK(t, os.Mkdir(dir, 0o700))

		boot := `{"Managed":true,"Spec":{"Labels":{"afakt.workload":"` + ids[name] + `"}}}`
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

	requireOK(t, os.Chmod(filepath.Join(provider.Folder(ids["unread"]), "owner"), 0))
	lock, err := os.Open(filepath.Join(provider.Folder(ids["live"]), "owner"))
	requireOK(t, err)

	defer func() { _ = lock.Close() }()

	requireOK(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))

	for range 2 {
		specs, stranded, err := provider.Running()
		requireOK(t, err)
		requireOK(t, adopt(ctx, worker.Workloads, provider.Folder, specs, stranded))

		if len(specs) != 1 || len(stranded) != 4 {
			t.Fatal("discovered", specs, stranded)
		}
	}

	for name, workloadID := range ids {
		record, err := store.Workload(ctx, workloadID)
		requireOK(t, err)

		data, err := os.ReadFile(filepath.Join(provider.Folder(workloadID), "work"))
		requireOK(t, err)

		live, lost := name == "live", name != "live" && name != "unread"
		_, err = os.Stat(filepath.Join(provider.Folder(workloadID), "lost"))

		if record.Lost != lost || (err == nil) != lost || (record.Generation > 0) != live ||
			string(data) != name {
			t.Error(name, "recorded", record, err)
		}

		spec.Labels = map[string]string{"afakt.workload": workloadID}
		spec.Owner = workload.Owner{WorkloadID: workloadID, Generation: 1}

		if lost {
			_, err = provider.Launch(ctx, spec)
			if !errors.Is(err, workload.ErrStopped) {
				t.Error(name, "started again:", err)
			}
		}
	}
}
