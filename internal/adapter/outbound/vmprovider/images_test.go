// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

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

	plan := boot{Managed: true}
	if err := plan.stageImages(t.Context(), "exit 1"); err == nil {
		t.Fatal("failed fetch accepted")
	}

	if _, err := os.Stat("managed"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed fetch left marker: %v", err)
	}

	if err := os.RemoveAll(bootDir); err != nil {
		t.Fatal(err)
	}

	if err := plan.stageImages(t.Context(), "echo resolved"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat("managed"); err != nil {
		t.Fatal(err)
	}
}

func TestFetchDeadline(t *testing.T) {
	t.Chdir(t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	plan := boot{Managed: true}
	start := time.Now()

	if err := plan.stageImages(ctx, "sleep 10 & wait"); err == nil || ctx.Err() == nil {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	if time.Since(start) > 5*time.Second || fetchLimit >= time.Minute {
		t.Fatal("fetch exceeded provisioning budget")
	}
}
