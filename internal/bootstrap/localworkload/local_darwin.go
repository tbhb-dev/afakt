// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	workloadLabel = "afakt.workload"
	answerWait    = 10 * time.Second // A running guest has this long to answer.
)

var errSilent = errors.New("the workload is still running and doesn't answer")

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

// find returns the provider and the boot record of a running local workload.
func find(workloadID string) (vmprovider.Provider, workload.WorkloadSpec, error) {
	var none workload.WorkloadSpec

	local, err := provider()
	if err != nil {
		return local, none, err
	}

	specs, err := local.RunningUnmanaged()
	if err != nil {
		return local, none, errors.Join(err)
	}

	for _, spec := range specs {
		if matches(spec, workloadID) {
			return local, spec, nil
		}
	}

	return local, none, fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
}

// connect attaches to a running workload whose guest answers a health check.
//
//nolint:ireturn // The provider returns the Guest port.
func connect(ctx context.Context, workloadID string) (port.Guest, error) {
	local, spec, err := find(workloadID)
	if err != nil {
		return nil, err
	}

	wait, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()

	guest, err := local.Launch(wait, spec)
	if err == nil {
		return guest, nil
	}

	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		err = errors.Join(errSilent, err)
	}

	return nil, fmt.Errorf("workload %q: %w", workloadID, err)
}

// Exec runs argv in a live local workload.
func (Workloads) Exec(
	ctx context.Context, workloadID string, args []string, stdout, stderr io.Writer,
) (int, error) {
	guest, err := connect(ctx, workloadID)
	if err != nil {
		return 0, err
	}

	var command workload.Command

	command.Args = args
	exit, err := guest.Exec(ctx, command, nil, stdout, stderr)

	return exit.Code, errors.Join(err)
}

// Delete stops a live local workload and releases its state.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	local, spec, err := find(workloadID)
	if err != nil {
		return err
	}

	// No health check: a guest that doesn't answer must still be deletable.
	guest, err := local.Attach(ctx, spec)
	if err != nil {
		return fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return errors.Join(guest.Kill(ctx))
}

func matches(spec workload.WorkloadSpec, workloadID string) bool {
	return spec.Owner.Generation == 0 && spec.Labels[workloadLabel] == workloadID
}
