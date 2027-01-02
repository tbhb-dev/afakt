// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// openReport is a server that never answers a report.
type openReport struct{}

func (openReport) Report(ctx context.Context, _ workloads.Report) (workloads.Answer, error) {
	<-ctx.Done()

	var none workloads.Answer

	return none, ctx.Err()
}

// A report that's open when a new certificate takes the place of the old one is cut
// off, to go again with the new one.
func TestReportOpensAgainAfterRenewal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var reporter Reporter

		reporter.Sender = openReport{}
		renewed := make(chan struct{})
		ended := make(chan error, 1)

		go func() {
			var report workloads.Report

			_, err := reporter.sendOne(t.Context(), report,
				func() <-chan struct{} { return renewed })
			ended <- err
		}()

		synctest.Wait()

		if len(ended) != 0 {
			t.Fatalf("the report ended before a renewal: %v", <-ended)
		}

		close(renewed)

		err := <-ended
		if !errors.Is(err, errRenewed) {
			t.Errorf("the report ended with %v", err)
		}
	})
}

// serverFile is the record of a worker that has this ID at a server, or of one
// without a server.
type serverFile struct{ workerID string }

func (f *serverFile) Read() (ServerRecord, error) {
	var server ServerRecord

	if f.workerID == "" {
		return server, ErrNoServer
	}

	server.WorkerID = f.workerID

	return server, nil
}

func (*serverFile) Write(ServerRecord) error            { return nil }
func (*serverFile) SetTrustBundle(jsontext.Value) error { return nil }

func (f *serverFile) Remove() error {
	f.workerID = ""

	return nil
}

// unwritten has one running machine, and fails once to write down that it has to end.
type unwritten struct {
	Folders

	tries, answered int
}

func (s *unwritten) Scan(context.Context) workloads.Folders {
	var (
		found    workloads.Folders
		instance workloads.Folder
	)

	found.Instances = append(found.Instances, instance)

	return found
}

func (s *unwritten) Cause(context.Context, workloads.Folder, workloads.Cause) error {
	s.tries++
	if s.tries == 1 {
		return errDiskFull
	}

	return nil
}

func (s *unwritten) Answered(context.Context, workloads.Folder, string) error {
	s.answered++

	return nil
}

// A removed worker keeps its server until each of its machines has the order to
// end, and forgets it then.
func TestRemovedWorkerKeepsItsServerUntilItsMachinesEnd(t *testing.T) {
	t.Parallel()

	const removed = "worker_01kc000000e008000000000004"

	file, folders := &serverFile{workerID: removed}, new(unwritten)

	var station Station

	station.member.Records, station.folders = file, folders
	station.log, station.gone = slog.New(slog.DiscardHandler), removed

	_, err := station.open(t.Context())
	if !errors.Is(err, errDiskFull) || file.workerID != removed {
		t.Fatalf("with a machine that has no order: %v, %q", err, file.workerID)
	}

	_, err = station.open(t.Context())
	if !errors.Is(err, ErrNoServer) || file.workerID != "" || folders.answered != 1 {
		t.Errorf("once each has one: %v, %q, %d", err, file.workerID, folders.answered)
	}
}
