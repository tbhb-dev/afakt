// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const workloadLabel = "afakt.workload"

var errBooting = errors.New("still booting: wait for it to start, then run the command again")

// Workloads manages local workloads across command invocations.
type Workloads struct{}

// assetsFolder is AFAKT_VM_ASSETS, or else a folder of the user's state.
func assetsFolder() (string, error) {
	if assets := os.Getenv("AFAKT_VM_ASSETS"); assets != "" {
		path, err := filepath.Abs(assets)

		return path, errors.Join(err)
	}

	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", fmt.Errorf("no absolute HOME or XDG_STATE_HOME: %w", os.ErrInvalid)
		}

		base = filepath.Join(home, ".local", "state")
	}

	return filepath.Join(base, "afakt", "workloads"), nil
}

// prepare makes the folder and the disks that a new workload needs.
func prepare(local vmprovider.Provider) error {
	err := local.CheckControlPath()
	if err != nil {
		return errors.Join(err)
	}

	if os.Getenv("AFAKT_VM_ASSETS") == "" {
		const private = 0o700

		// A folder that was already there may be open to others.
		//nolint:gosec // A folder needs the search bit.
		err = errors.Join(os.MkdirAll(local.Assets, private), os.Chmod(local.Assets, private))
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(vmprovider.PrepareDisks(local.Assets))
}

func provider() (vmprovider.Provider, error) {
	var local vmprovider.Provider

	assets, err := assetsFolder()
	if err != nil {
		return local, err
	}

	exe, err := os.Executable()
	if err != nil {
		return local, errors.Join(err)
	}

	local.Assets = assets
	local.State = filepath.Join(assets, "local")
	local.Binary = filepath.Join(filepath.Dir(exe), "afakt-workload")

	return local, nil
}

// Create boots a new unmanaged workload and returns its ID.
func (Workloads) Create(ctx context.Context) (string, error) {
	local, err := provider()
	if err != nil {
		return "", err
	}

	err = prepare(local)
	if err != nil {
		return "", err
	}

	workloadID := rand.Text()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{workloadLabel: workloadID}
	spec.ImageRef = "alpine"

	// A prepared offline fixture contains the digest of its Alpine image.
	data, err := os.ReadFile(filepath.Join(local.Assets, "digest"))
	if err == nil {
		spec.ImageRef += "@" + strings.TrimSpace(string(data))
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", errors.Join(err)
	}

	_, err = local.Launch(ctx, spec)
	if errors.Is(err, workload.ErrStopped) {
		// The guest's console is lost, so name the likely cause.
		return "", fmt.Errorf("stopped while booting: the image may lack a tool, or check %s: %w",
			filepath.Join(local.Assets, "workspace.ext4"), err)
	}

	if err != nil {
		return "", errors.Join(err)
	}

	return workloadID, nil
}

//nolint:ireturn // The provider returns the Guest port.
func find(_ context.Context, workloadID string) (port.Guest, error) {
	local, lost, err := lookup(workloadID)
	if err != nil {
		return nil, err
	}

	if lost {
		return nil, fmt.Errorf("workload %q is lost: its supervisor is gone: run "+
			"'afakt workload delete --local %s' to delete it and its data: %w",
			workloadID, workloadID, workload.ErrStopped)
	}

	guest, err := local.Adopt(workloadID)
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// live finds a workload that can take a command.
//
//nolint:ireturn // The provider returns the Guest port.
func live(ctx context.Context, workloadID string) (port.Guest, error) {
	guest, err := find(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	local, err := provider()
	if err != nil {
		return nil, err
	}

	if local.Booting(workloadID) {
		return nil, fmt.Errorf("workload %q is %w", workloadID, errBooting)
	}

	return guest, nil
}

// lookup says whether the workload with this ID is lost.
func lookup(workloadID string) (vmprovider.Provider, bool, error) {
	local, err := provider()
	if err != nil {
		return local, false, err
	}

	lost, err := local.Lost(workloadID)
	if errors.Is(err, os.ErrNotExist) {
		return local, false, fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
	}

	if err != nil {
		return local, false, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return local, lost, nil
}

// List describes the local workloads, newest first.
func (Workloads) List(context.Context) ([]workload.Local, error) {
	local, err := provider()
	if err != nil {
		return nil, err
	}

	found, skipped, err := local.List()
	for _, left := range skipped {
		slog.Warn("local workload folder not listed", "folder", left.Dir, "reason", left.Reason)
	}

	return found, errors.Join(err)
}

// Exec runs argv in a live local workload. A nil stdin gives it an empty input.
func (Workloads) Exec(
	ctx context.Context,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, error) {
	const bothSignals = 2

	signals := make(chan os.Signal, bothSignals)

	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	connect := func(ctx context.Context) (port.Guest, error) { return live(ctx, workloadID) }

	return execute(ctx, connect, args, stdin, stdout, stderr, signals)
}

// Delete stops a running local workload, or discards a lost one. Either way,
// its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	local, lost, err := lookup(workloadID)
	if err != nil {
		return err
	}

	if lost {
		err = local.DiscardLost(workloadID)
		if err != nil {
			return fmt.Errorf("delete lost workload %q: %w", workloadID, err)
		}

		return nil
	}

	guest, err := find(ctx, workloadID)
	if err != nil {
		return err
	}

	err = guest.Kill(ctx)
	if err != nil {
		return fmt.Errorf("delete workload %q: its supervisor holds its lock and didn't stop, "+
			"so its folder is kept: wait a moment and run the command again: %w", workloadID, err)
	}

	return nil
}
