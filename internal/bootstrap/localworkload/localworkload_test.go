// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// TestLocalControlKey boots a real guest. Exec and Delete each find the live
// supervisor again and must recover its control key from the boot record.
func TestLocalControlKey(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)
	vmprovidertest.InstallSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	var (
		workloads localworkload.Workloads
		opts      workload.LocalOptions
	)

	workloadID, err := workloads.Create(ctx, opts, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	deleted := false

	defer func() {
		if !deleted {
			_ = workloads.Delete(context.Background(), workloadID)
		}
	}()

	key := vmprovidertest.BootKey(t, assets)

	requireExec(ctx, t, workloadID)

	if !bytes.Equal(key, vmprovidertest.BootKey(t, assets)) {
		t.Fatal("finding the workload changed its control key")
	}

	err = workloads.Delete(ctx, workloadID)
	if err != nil {
		t.Fatal(err)
	}

	deleted = true

	left, err := os.ReadDir(filepath.Join(assets, "local"))
	if err != nil || len(left) != 0 {
		t.Fatalf("leftover state: %v, %v", left, err)
	}

	t.Log("created", workloadID, "found it twice with its", len(key), "byte key, deleted it")
}

// TestRunMain runs main processes in real guests. The guest gets nothing from the
// caller's environment, and a canceled run stops and removes its workload.
func TestRunMain(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires prepared VM assets")
	}

	const sentinel = "synthetic-credential-sentinel"

	t.Setenv("AFAKT_STORAGE_ASSETS", assets)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", sentinel)
	vmprovidertest.InstallSupervisor(t, assets)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var opts workload.LocalOptions

	for script, want := range map[string]int{
		"env; echo err >&2; exit 7":        7,
		"echo err >&2; echo up; sleep 300": app.UnknownStatus, // Canceled at its first output.
	} {
		run, stop := context.WithCancel(ctx)
		defer stop()

		var stderr bytes.Buffer

		canceled := want == app.UnknownStatus
		stdout := &vmprovidertest.Writes{Buffer: bytes.Buffer{}, Seen: func() {
			if canceled {
				stop()
			}
		}}
		began := time.Now()
		workloadID, code, err := (localworkload.Workloads{}).RunMain(
			run, opts, []string{"sh", "-c", script}, stdout, &stderr,
		)
		_, gone := (localworkload.Workloads{}).View(ctx, workloadID)

		if code != want || errors.Is(err, context.Canceled) != canceled ||
			(err == nil) == canceled || !errors.Is(gone, os.ErrNotExist) ||
			strings.Contains(stdout.String(), sentinel) || stderr.String() != "err\n" {
			t.Fatalf("%q: %d, %v, %v, %q, %q",
				script, code, err, gone, stdout.String(), stderr.String())
		}

		t.Log(script, workloadID, code, time.Since(began).Round(time.Millisecond))
	}
}

// TestPinnedImage boots the VM image that this build is pinned to, from an empty
// home folder like that of a new user.
func TestPinnedImage(t *testing.T) {
	assets := os.Getenv("AFAKT_VZ_TEST")
	if assets == "" {
		t.Skip("requires a signed supervisor and the network")
	}

	vmprovidertest.InstallSupervisor(t, assets)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AFAKT_STORAGE_ASSETS", "")

	file := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	var (
		workloads      localworkload.Workloads
		run            workload.LocalRun
		stdout, stderr bytes.Buffer
	)

	defer func() {
		// Run names the workload first, also when it fails later.
		workloadID, _, _ := strings.Cut(stderr.String(), "\n")

		err := workloads.Delete(context.Background(), workloadID)
		if err != nil {
			t.Errorf("delete %q: %v", workloadID, err)
		}
	}()

	run.Command = strings.Fields("echo booted")

	code, err := workloads.Run(ctx, run, nil, &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "booted\n" {
		t.Fatalf("run: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}

	view, err := workloads.View(ctx, strings.TrimSpace(stderr.String()))
	if err != nil ||
		!strings.HasPrefix(view.VMImage, "ghcr.io/tbhb-dev/afakt-vm-base-arm64@sha256:") {
		t.Fatalf("view: %+v, %v", view, err)
	}

	t.Log("booted", view.VMImage)
}

func requireExec(ctx context.Context, t *testing.T, workloadID string) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	// The workspace belongs to the user that runs commands.
	command := []string{"sh", "-c", "touch /workspace/mine && echo found"}

	code, err := (localworkload.Workloads{}).Exec(ctx, workloadID, command, nil, &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "found\n" {
		t.Fatalf("exec: %d, %v, %q, %q", code, err, stdout.String(), stderr.String())
	}
}
