// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Share the stand-in supervisor.

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const short = 200 * time.Millisecond // Into a push.

var errPush = errors.New("the Git server is away")

// checkpointed provides a real handle, whose stand-in guest is healthy, and
// takes its pushes.
type checkpointed struct {
	*guest

	push func(context.Context) error
}

func (checkpointed) Health(context.Context) error { return nil }

func (checkpointed) ExtractArchive(context.Context, int64, io.Writer) error {
	return workload.ErrArchiveTooLarge
}

//nolint:ireturn // VMProvider contract.
func (c checkpointed) Launch(context.Context, workload.WorkloadSpec) (port.Guest, error) {
	return c, nil
}

func (checkpointed) Discard(context.Context, workload.WorkloadSpec) error { return nil }

func (checkpointed) RecordLease(
	context.Context, workload.Lease, workload.Action,
) error {
	return nil
}

func (c checkpointed) PushWIP(ctx context.Context, _ port.Guest, _ string) error {
	return c.push(ctx)
}

func stored(context.Context) error { return nil }

func refused(context.Context) error { return errPush }

func hanging(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

type checkpointCase struct {
	push    func(context.Context) error
	archive io.Writer
	ttl     time.Duration
	revoke  bool
	want    error
	kept    bool
}

// A checkpoint deletes the work only once it's stored elsewhere. Otherwise the
// disk stays, and the error says where.
func TestCheckpointKeepsUnpushedWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]checkpointCase{
		"push works":          {stored, nil, 0, false, nil, false},
		"push fails":          {refused, nil, 0, false, errPush, true},
		"expires in the push": {hanging, nil, short, false, context.Canceled, true},
		"revoked in the push": {hanging, nil, 0, true, context.Canceled, false},
		"archive fails":       {stored, io.Discard, 0, false, workload.ErrArchiveTooLarge, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkCheckpoint(t, test)
		})
	}
}

func checkCheckpoint(t *testing.T, test checkpointCase) {
	t.Helper()

	const work = "a day of work"

	handle, listener, process := fakeSupervisor(t)
	answering(handle, listener, process)

	disk := filepath.Join(handle.dir, workDisk)
	writeErr := os.WriteFile(disk, []byte(work), privateFile)

	var (
		spec   workload.WorkloadSpec
		limits app.Limits
	)

	spec.Owner, spec.TTL = handle.owner, test.ttl
	fake := checkpointed{guest: handle, push: test.push}

	session, err := app.Create(t.Context(), fake, fake, "lease", 1, spec, limits)
	if errors.Join(writeErr, err) != nil || session == nil {
		t.Fatal(writeErr, err)

		return
	}

	if test.revoke {
		time.AfterFunc(short, func() { _ = session.Revoke(context.Background()) })
	}

	err = session.Checkpoint(t.Context(), fake, "refs/wip/agent", test.archive, 0)
	data, _ := os.ReadFile(disk) //nolint:gosec // The test's own directory.
	said := err != nil && strings.Contains(err.Error(), "still on the disk "+disk)

	if !errors.Is(err, test.want) || !handle.exited(0) ||
		said != test.kept || (string(data) == work) != test.kept {
		t.Fatalf("checkpoint: %v, disk: %q", err, data)
	}
}
