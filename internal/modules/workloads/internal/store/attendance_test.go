// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// attendedUse is the use cases on a database, with what a test reads of them.
func attendedUse(t *testing.T) (*app.ReportService, *storetest.Server) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), sqlitetest.Path(t), store.Migrations())
	noError(t, err)
	t.Cleanup(func() { _ = opened.Close() })

	records := storetest.NewServer(opened)

	var deps app.Deps

	deps.Store = records.Store

	return app.NewReportService(deps, "test"), records
}

// createAttended creates a workload whose caller attends it, or doesn't.
func createAttended(
	t *testing.T, reports *app.ReportService, name string, attended bool,
) workloads.CreatedWorkload {
	t.Helper()

	created, err := reports.CreateWorkload(t.Context(), workloads.CreateWorkloadRequest{
		ProjectID: useProject, Name: name, RequestKey: name, TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: "job", Resources: workloads.JobResources{VCPUs: 2, Memory: "8GiB"},
			Containers: []workloads.JobContainer{{
				Name: "main", Image: "example.test/tools@" + domain.Digest(nil),
				Command: []string{}, StdinContent: nil,
			}},
			LLMProfile: "", Credentials: nil,
		},
		Attended: attended,
	})
	noError(t, err)

	return created
}

// The server stops an instance whose client stops asking, after 30 s and not
// before. It leaves alone one whose client keeps asking, and one that nobody
// attends, as that of a create.
func TestAbandonedInstanceStops(t *testing.T) {
	t.Parallel()

	reports, records := attendedUse(t)
	gone := createAttended(t, reports, "gone", true)
	kept := createAttended(t, reports, "kept", true)
	alone := createAttended(t, reports, "alone", false)

	state := func(created workloads.CreatedWorkload) workloads.Instance {
		got, err := records.ReadInstance(
			t.Context(),
			useProject,
			created.WorkloadID,
			created.InstanceID,
		)
		noError(t, err)

		return got
	}

	now := time.Now()

	for second := range 45 {
		if second%5 == 0 {
			reports.Attend(kept.InstanceID)
		}

		noError(t, reports.StopAbandoned(t.Context(), slog.New(slog.DiscardHandler), now))

		now = now.Add(time.Second)

		want := time.Duration(second)*time.Second >= domain.ClientSilence
		if stopped := !state(gone).StopRequestedAt.IsZero(); stopped != want {
			t.Fatalf("after %d s: stopped %t", second, stopped)
		}
	}

	for name, created := range map[string]workloads.CreatedWorkload{"kept": kept, "alone": alone} {
		if got := state(
			created,
		); !got.StopRequestedAt.IsZero() ||
			got.State == workloads.InstanceEnded {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// flakyStore fails the first two reads of the attended instances.
type flakyStore struct {
	app.Store

	reads atomic.Int32
}

var errRead = errors.New("the database is down")

func (s *flakyStore) ListAttended(ctx context.Context) ([]domain.InstanceRecord, error) {
	if s.reads.Add(1) <= 2 {
		return nil, errRead
	}

	return s.Store.ListAttended(ctx)
}

// The watch looks again after a failure, and logs a repeated one only once.
func TestWatchClientsGoesOnAfterAFailure(t *testing.T) {
	t.Parallel()

	_, records := attendedUse(t)
	failing := &flakyStore{Store: records.Store, reads: atomic.Int32{}}

	var (
		deps app.Deps
		logs strings.Builder
	)

	deps.Store = failing
	reports := app.NewReportService(deps, "test")
	stop := reports.WatchClients(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)))

	for deadline := time.Now().Add(30 * time.Second); failing.reads.Load() < 4; {
		if time.Now().After(deadline) {
			t.Fatal("the watch doesn't look again")
		}

		time.Sleep(10 * time.Millisecond)
	}

	// The last look has returned by then, so nothing writes the log anymore.
	stop()

	if strings.Count(logs.String(), "tries again") != 1 ||
		strings.Count(logs.String(), "looked after the clients") != 1 {
		t.Errorf("logged %q", logs.String())
	}
}
