// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const studio = "studio"

type registry struct {
	app.Store // Nil.

	records []workloads.WorkerRecord
	err     error
}

func (r registry) ListWorkers(context.Context) ([]workloads.WorkerRecord, error) {
	return slices.Clone(r.records), r.err
}

func (r registry) HeldWorkloads(context.Context, string) (workloads.Held, error) {
	var none workloads.Held

	return none, nil
}

func (r registry) ReadWorker(_ context.Context, ref string) (workloads.WorkerRecord, error) {
	for _, found := range r.records {
		if found.Name == ref || found.ID == ref {
			return found, r.err
		}
	}

	return workloads.WorkerRecord{}, errors.Join(workloads.ErrWorkerNotFound, r.err)
}

func (r registry) SetWorkerLabels(
	context.Context, string, uint64, map[string]string,
) (workloads.WorkerRecord, error) {
	return workloads.WorkerRecord{}, r.err
}

func (r registry) SetWorkerUnschedulable(
	context.Context, string, uint64, bool,
) (workloads.WorkerRecord, error) {
	return workloads.WorkerRecord{}, r.err
}

func record(name, version, reason string) workloads.WorkerRecord {
	var found workloads.WorkerRecord

	found.Name, found.Version, found.NotReadyReason = name, version, reason
	found.ReportedAt = time.Now()

	return found
}

// Safety: a worker without a report for 30 seconds shows as unknown, at each read anew.
// The list is by name, and each worker's condition is its own.
func TestList(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		directory := app.NewDirectory(app.Deps{Store: registry{nil, []workloads.WorkerRecord{
			record(studio, "dev", ""), record("a-b", "v0.1.0", ""),
			record("a1", "dev", "NoHypervisor"),
		}, nil}}, "dev", nil)

		check := func(want ...string) {
			t.Helper()

			found, err := directory.List(t.Context())

			got := make([]string, 0, len(found))
			for _, one := range found {
				got = append(got, one.Name+" "+one.Ready.Status+" "+one.Ready.Reason)
			}

			if err != nil || !slices.Equal(got, want) {
				t.Errorf("got %q, %v, want %q", got, err, want)
			}
		}
		fresh := []string{"a-b false VersionMismatch", "a1 false NoHypervisor", studio + " true "}

		check(fresh...)
		time.Sleep(30 * time.Second)
		check(fresh...)
		time.Sleep(time.Millisecond)
		check("a-b unknown NoReports", "a1 unknown NoReports", studio+" unknown NoReports")
	})

	_, err := app.NewDirectory(app.Deps{Store: registry{nil, nil, io.ErrClosedPipe}}, "dev", nil).
		List(t.Context())
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("got %v", err)
	}
}

// One worker has the condition that the list gives it.
func TestGet(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		records := []workloads.WorkerRecord{record(studio, "dev", "")}
		directory := app.NewDirectory(app.Deps{Store: registry{nil, records, nil}}, "dev", nil)

		time.Sleep(time.Minute)

		found, err := directory.Get(t.Context(), studio)
		if err != nil || found.Name != studio || found.Ready.Reason != "NoReports" {
			t.Errorf("got %+v, %v", found, err)
		}

		_, err = directory.Get(t.Context(), otherName)
		if !errors.Is(err, workloads.ErrWorkerNotFound) {
			t.Errorf("another name: %v", err)
		}
	})
}
