// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// claimedStored is a store whose start s the worker w has claimed.
func claimedStored(t *testing.T) *stored {
	t.Helper()

	store := newStored()

	_, err := claims(store.memory).Claim(t.Context(), holder())
	if err != nil {
		t.Fatal(err)
	}

	return store
}

func part(offset int64, data string) workloads.OutputPart {
	return workloads.OutputPart{
		StartID: "s", WorkerID: "w", Run: 2, Reservation: 1, Stream: workloads.Stdout,
		Offset: offset, Size: int64(len(data)), Digest: domain.Digest([]byte(data)),
	}
}

// Parts are stored one after the other, a repeated one gets its answer, and a
// read returns what's stored.
func TestOutput(t *testing.T) {
	t.Parallel()

	store := claimedStored(t)
	service := contentService(store, newShelf())

	for _, step := range []struct {
		offset int64
		data   string
		next   int64
		want   error
	}{
		{0, "one ", 4, nil},
		{0, "one ", 4, nil}, // Again.
		{0, "other", 0, workloads.ErrOutputConflict},
		{9, "gap", 0, workloads.ErrOutputConflict},
		{4, "two", 7, nil},
	} {
		answer, err := service.StoreOutput(t.Context(), part(step.offset, step.data),
			bytes.NewReader([]byte(step.data)))
		if !errors.Is(err, step.want) || answer.NextOffset != step.next || answer.Stop {
			t.Errorf("%q at %d: %+v, %v", step.data, step.offset, answer, err)
		}
	}

	query := workloads.OutputQuery{
		ProjectID: projectID, WorkloadID: "a", StartID: "s", Stream: workloads.Stdout,
		Offset: 2, Size: 100,
	}

	slice, err := service.ReadOutput(t.Context(), query)
	if err != nil || string(slice.Data) != "e two" || slice.End != 7 ||
		slice.State != workloads.StreamOpen {
		t.Errorf("read %+v, %v", slice, err)
	}

	query.Offset = 8

	_, err = service.ReadOutput(t.Context(), query)
	if !errors.Is(err, workloads.ErrOutputOffset) {
		t.Errorf("behind the end: %v", err)
	}

	if len(store.broken) != 0 {
		t.Error(store.broken)
	}
}

// Safety: a part that's beyond a limit, that comes from another sender or whose
// write fails isn't part of the stream, and its record doesn't stay writing.
func TestOutputRefused(t *testing.T) {
	t.Parallel()

	const data = "bytes"

	store, objects := claimedStored(t), newShelf()
	service := contentService(store, objects)
	send := func(sent workloads.OutputPart) (workloads.OutputAnswer, error) {
		return service.StoreOutput(t.Context(), sent, bytes.NewReader([]byte(data)))
	}

	other := part(0, data)
	other.WorkerID = "x"

	_, err := send(other)
	if !errors.Is(err, workloads.ErrOutputRefused) || len(store.content) != 0 {
		t.Errorf("another worker: %v, %d records", err, len(store.content))
	}

	for _, fails := range []string{
		"DeploymentID", "LockStart", "OutputPart", "OutputUsage", "BeginContent", "CompleteContent",
		"AppendPart",
	} {
		store.fail = fails

		_, err = send(part(0, data))
		if !errors.Is(err, errDown) {
			t.Errorf("failing %s: %v", fails, err)
		}
	}

	store.fail, objects.fails = "", errDown

	_, err = send(part(0, data))
	if !errors.Is(err, errDown) {
		t.Errorf("a failed write: %v", err)
	}

	for id := range store.content {
		if !store.discarded[id] && !store.available[id] {
			t.Errorf("%s stays writing", id)
		}
	}

	objects.fails = nil
	store.usage.Stored = domain.MaxOutputStartSize

	answer, err := send(part(0, data))
	if err != nil || answer != (workloads.OutputAnswer{NextOffset: 0, Stop: true}) ||
		!store.start("s").OutputMissing {
		t.Errorf("over the limit: %+v, %v", answer, err)
	}
}

// A part that another request stored while this one wrote it is discarded.
func TestOutputStoredMeanwhile(t *testing.T) {
	t.Parallel()

	const data = "bytes"

	store, objects := claimedStored(t), newShelf()
	objects.during = func() {
		store.parts = append(store.parts, workloads.StoredPart{
			Offset: 0, Size: int64(len(data)), Digest: domain.Digest([]byte(data)),
			ObjectName: "other", ObjectNUID: "nuid",
		})
	}

	answer, err := contentService(store, objects).StoreOutput(
		t.Context(), part(0, data), bytes.NewReader([]byte(data)))
	if err != nil || answer.NextOffset != int64(len(data)) || len(store.discarded) != 1 ||
		len(store.parts) != 1 {
		t.Errorf("got %+v, %v, discarded %v", answer, err, store.discarded)
	}
}

// Safety: only the holder of a claimed start without a stop gets its input, and
// never a damaged one.
func TestReadInput(t *testing.T) {
	t.Parallel()

	store, objects := claimedStored(t), newShelf()
	service := contentService(store, objects)
	request := workloads.InputRequest{StartID: "s", WorkerID: "w", Run: 2, Reservation: 1}

	_, err := service.ReadInput(t.Context(), request)
	if !errors.Is(err, workloads.ErrNoInput) {
		t.Errorf("without an input: %v", err)
	}

	objects.objects["o"] = []byte("input")
	store.input["s"] = workloads.StoredPart{
		Offset: 0, Size: 5, Digest: domain.Digest([]byte("input")), ObjectName: "o", ObjectNUID: "n",
	}

	got, err := service.ReadInput(t.Context(), request)
	if err != nil || string(got.Data) != "input" || got.Digest != store.input["s"].Digest {
		t.Errorf("got %+v, %v", got, err)
	}

	objects.objects["o"] = []byte("inpux")

	_, err = service.ReadInput(t.Context(), request)
	if !errors.Is(err, workloads.ErrContentDamaged) {
		t.Errorf("damaged: %v", err)
	}

	other := request
	other.WorkerID = "x"

	_, err = service.ReadInput(t.Context(), other)
	if !errors.Is(err, workloads.ErrInputRefused) {
		t.Errorf("another worker: %v", err)
	}

	other.StartID = "t"

	_, err = service.ReadInput(t.Context(), other)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) {
		t.Errorf("an unknown start: %v", err)
	}
}
