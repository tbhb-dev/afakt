// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// Safety: a read gives a project only its own workloads and their instances.
func TestWorkloadReader(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	reader := app.NewWorkloadReader(app.Deps{Store: store})

	got, err := reader.GetWorkload(t.Context(), projectID, "a")
	if err != nil || got.ID != "a" {
		t.Errorf("got %+v, %v", got, err)
	}

	got, err = reader.GetWorkload(t.Context(), otherName, "a")
	if !errors.Is(err, workloads.ErrWorkloadNotFound) || got.ID != "" {
		t.Errorf("another project got %+v, %v", got, err)
	}

	wantMany(t, reader, store)
}

// wantMany reads many at once, an instance, and what fails.
func wantMany(t *testing.T, reader app.WorkloadReader, store *memory) {
	t.Helper()

	store.reserve("b", "r", "w")

	many, err := reader.GetWorkloadsByIDs(t.Context(), projectID, []string{"a", "b", "c"})
	if err != nil || len(many) != 2 {
		t.Errorf("got %+v, %v", many, err)
	}

	instance, err := reader.GetInstance(t.Context(), projectID, "a", "s")
	if err != nil || instance.ID != "s" {
		t.Errorf("got %+v, %v", instance, err)
	}

	wantFailure(t, reader, store)
}

func wantFailure(t *testing.T, reader app.WorkloadReader, store *memory) {
	t.Helper()

	store.fail = "GetWorkloadsByIDs"

	none, err := reader.GetWorkloadsByIDs(t.Context(), projectID, nil)
	if err != nil || len(none) != 0 {
		t.Errorf("no ID: %+v, %v", none, err)
	}

	_, err = reader.GetWorkload(t.Context(), projectID, "a")
	if !errors.Is(err, errDown) {
		t.Errorf("a failed read: %v", err)
	}
}
