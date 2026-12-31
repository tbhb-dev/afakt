// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"testing"
)

// Safety: a record with a step that failed isn't there, so the marker allows no
// creation and no report has a start time or an exit that isn't on the disk.
func TestRecorderSteps(t *testing.T) {
	t.Parallel()

	for _, step := range steps() {
		for _, record := range []string{markerRecord, startedRecord, finishedRecord} {
			t.Run(record+" "+string(step), func(t *testing.T) {
				t.Parallel()
				checkRecorderStep(t, failingDisk(record, step))
			})
		}
	}
}

func checkRecorderStep(t *testing.T, disk *faulty) {
	t.Helper()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	rec := recorderOf(dir)

	rec.writer, rec.now = disk.writer(), ticking()
	told := watched(rec)

	marked := told.Created()
	if (marked != nil) != (disk.record == markerRecord) {
		t.Fatalf("marker: %v", marked)
	}

	if marked != nil {
		if onlyInstance(t, provider).Marker {
			t.Fatal("a marker is there after its write failed")
		}

		return // Nothing starts.
	}

	told.Exited(3)
	checkExitStep(t, provider, rec, disk)
}

// checkExitStep writes the exit while the disk fails, and again once it works.
func checkExitStep(t *testing.T, provider Provider, rec *recorder, disk *faulty) {
	t.Helper()

	first := rec.recordExit(3)
	broken := onlyInstance(t, provider)

	hasStart := disk.record != startedRecord
	if !errors.Is(first, errFull) || broken.ExitCode != nil ||
		broken.StartedAt.IsZero() == hasStart {
		t.Fatalf("broken: %v, %+v", first, broken)
	}

	disk.broken.Store(false)

	err := rec.recordExit(3)
	after := onlyInstance(t, provider)

	if err != nil || after.ExitCode == nil || *after.ExitCode != 3 ||
		!after.StartedAt.Equal(rec.startedAt) || !after.FinishedAt.After(after.StartedAt) {
		t.Fatalf("after: %v, %+v", err, after)
	}
}
