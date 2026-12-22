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
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const workloadLabel = "afakt.workload"

// Workloads manages local workloads across command invocations.
type Workloads struct{}

func folders(ctx context.Context) (vmprovider.Provider, error) {
	var local vmprovider.Provider

	assets, err := config.LocalAssets(os.LookupEnv)
	if err != nil {
		return local, errors.Join(err)
	}

	// The CLI is pure Go. getconf calls confstr(_CS_DARWIN_USER_TEMP_DIR)
	// even when the invoking shell supplies a different TMPDIR.
	temp, err := exec.CommandContext(ctx, "/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return local, fmt.Errorf("get user temporary directory: %w", err)
	}

	local.Sockets = filepath.Join(strings.TrimSuffix(string(temp), "\n"), "afakt")
	if !filepath.IsAbs(local.Sockets) {
		return local, fmt.Errorf("no absolute user temporary directory: %w", os.ErrInvalid)
	}

	if assets != "" {
		local.Assets, err = filepath.Abs(assets)
		local.State = filepath.Join(local.Assets, "local")

		return local, errors.Join(err)
	}

	home := os.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return local, fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	support := config.MacSupport(home)
	local.Assets = filepath.Join(support, "workloads")
	local.State = filepath.Join(support, "state")
	local.Logs = filepath.Join(home, "Library", "Logs", "dev.afakt")
	local.Cache = filepath.Join(home, "Library", "Caches", "dev.afakt")

	return local, nil
}

// prepare makes the folder and the disks that a new workload needs.
func prepare(local vmprovider.Provider) error {
	err := local.CheckControlPath()
	if err != nil {
		return errors.Join(err)
	}

	if local.Cache != "" {
		err = prepareFolders(local)
		if err != nil {
			return err
		}
	}

	return errors.Join(vmprovider.PrepareDisks(local.Assets))
}

func prepareFolders(local vmprovider.Provider) error {
	for _, folder := range []string{local.Assets, local.State, local.Cache, local.Logs} {
		const private = 0o700

		// A folder that was already there may be open to others.
		//nolint:gosec // A folder needs the search bit.
		err := errors.Join(os.MkdirAll(folder, private), os.Chmod(folder, private))
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}

func provider(ctx context.Context) (vmprovider.Provider, error) {
	local, err := folders(ctx)
	if err != nil {
		return local, err
	}

	exe, err := os.Executable()
	if err != nil {
		return local, errors.Join(err)
	}

	local.Binary = filepath.Join(filepath.Dir(exe), "afakt-workload")

	return local, nil
}

// Create boots a new unmanaged workload and returns its ID.
func (Workloads) Create(ctx context.Context) (string, error) {
	local, err := provider(ctx)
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
func find(ctx context.Context, workloadID string) (port.Guest, error) {
	local, err := provider(ctx)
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

	connect := func(ctx context.Context) (port.Guest, error) { return find(ctx, workloadID) }

	return execute(ctx, connect, args, stdin, stdout, stderr, signals)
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
