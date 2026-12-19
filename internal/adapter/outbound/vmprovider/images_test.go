// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor launch record.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// A failed pull precedes disk creation. Retrying the same launch must be safe.
func TestManagedFetchRetry(t *testing.T) {
	t.Chdir(t.TempDir())

	var plan boot

	plan.Managed = true

	// With no registry client available the embedded pull must fail.
	t.Setenv("PATH", t.TempDir())

	err := plan.stageImages(t.Context(), imagesScript)
	if err == nil {
		t.Fatal("failed fetch accepted")
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed fetch left marker: %v", err)
	}

	err = os.RemoveAll(bootDir)
	if err != nil {
		t.Fatal(err)
	}

	err = plan.stageImages(t.Context(), "test ! -e ../managed && echo resolved")
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat("managed")
	if err != nil {
		t.Fatal(err)
	}
}

func TestFetchDeadline(t *testing.T) {
	t.Chdir(t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	var plan boot

	plan.Managed = true

	start := time.Now()

	err := plan.stageImages(ctx, "sleep 10 & wait")
	if err == nil || ctx.Err() == nil {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("timed out fetch left marker: %v", err)
	}

	if time.Since(start) > 5*time.Second || fetchLimit+time.Second >= time.Minute {
		t.Fatal("fetch exceeded provisioning budget")
	}
}
