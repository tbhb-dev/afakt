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

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const workloadLabel = "afakt.workload"

// Workloads manages local workloads across command invocations.
type Workloads struct{}

func provider() (vmprovider.Provider, error) {
	var local vmprovider.Provider

	assets := os.Getenv("AFAKT_VM_ASSETS")
	if assets == "" {
		return local, fmt.Errorf("AFAKT_VM_ASSETS must be set: %w", os.ErrInvalid)
	}

	assets, err := filepath.Abs(assets)
	if err != nil {
		return local, errors.Join(err)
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
	if err != nil {
		return "", errors.Join(err)
	}

	return workloadID, nil
}

//nolint:ireturn // The provider returns the Guest port.
func find(ctx context.Context, workloadID string) (port.Guest, error) {
	local, err := provider()
	if err != nil {
		return nil, err
	}

	specs, err := local.RunningUnmanaged()
	if err != nil {
		return nil, errors.Join(err)
	}

	for _, spec := range specs {
		if matches(spec, workloadID) {
			guest, err := local.Launch(ctx, spec)
			if err != nil {
				return nil, fmt.Errorf("workload %q: %w", workloadID, err)
			}

			return guest, nil
		}
	}

	return nil, fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
}

// Exec runs argv in a live local workload.
func (Workloads) Exec(
	ctx context.Context, workloadID string, args []string, stdout, stderr io.Writer,
) (int, error) {
	guest, err := find(ctx, workloadID)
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
	guest, err := find(ctx, workloadID)
	if err != nil {
		return err
	}

	return errors.Join(guest.Kill(ctx))
}

func matches(spec workload.WorkloadSpec, workloadID string) bool {
	return spec.Owner.Generation == 0 && spec.Labels[workloadLabel] == workloadID
}
