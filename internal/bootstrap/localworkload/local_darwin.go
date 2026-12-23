// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const workloadLabel = "afakt.workload"

var errBooting = errors.New("still booting: wait for it to start, then run the command again")

// Workloads manages local workloads across command invocations.
type Workloads struct{}

// assetsFolder is AFAKT_VM_ASSETS, or else a folder of the user's state.
func assetsFolder() (string, error) {
	assets := config.ResolveFolders(os.LookupEnv, "").Assets
	if assets == "" {
		return "", fmt.Errorf("no absolute HOME or XDG_STATE_HOME: %w", os.ErrInvalid)
	}

	path, err := filepath.Abs(assets)

	return path, errors.Join(err)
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

// Create boots a new unmanaged workload and returns its ID. A command becomes
// its main process.
func (Workloads) Create(ctx context.Context, command []string) (string, error) {
	err := checkCommand(command)
	if err != nil {
		return "", err
	}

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
	spec.Command = command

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

// checkCommand refuses a command that wouldn't reach the guest as written. The
// error never repeats it.
func checkCommand(command []string) error {
	// A guest request is one frame of 64 KiB, and escaping can grow the text.
	const limit = 32 << 10

	// The guest's shell hands the first word to exec, which takes a leading -
	// for an option.
	if len(command) > 0 && strings.HasPrefix(command[0], "-") {
		return fmt.Errorf("the command's first word can't start with -, "+
			"which the guest's shell reads as an option: %w", os.ErrInvalid)
	}

	data, err := json.Marshal(command)
	if err != nil {
		return errors.Join(err)
	}

	if len(data) > limit || slices.ContainsFunc(command, func(arg string) bool {
		return !utf8.ValidString(arg)
	}) {
		return fmt.Errorf("the command must be UTF-8 and at most 32 KiB: %w", os.ErrInvalid)
	}

	return nil
}

// enter finds a live workload whose main process hasn't ended.
//
//nolint:ireturn // The provider returns the Guest port.
func enter(ctx context.Context, workloadID string) (port.Guest, error) {
	guest, err := live(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	local, err := provider()
	if err != nil {
		return nil, err
	}

	status, ended, err := local.Exited(workloadID)
	if err != nil {
		return nil, errors.Join(err)
	}

	if ended {
		return nil, fmt.Errorf("workload %q: its main process has ended with status %d: %w",
			workloadID, status, workload.ErrStopped)
	}

	return guest, nil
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
	if err != nil {
		return local, false, refusal(workloadID, err)
	}

	return local, lost, nil
}

// refusal says why a command can't use the workload with this ID.
func refusal(workloadID string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
	}

	return fmt.Errorf("workload %q: %w", workloadID, err)
}

// View describes one local workload.
func (Workloads) View(_ context.Context, workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	local, err := provider()
	if err != nil {
		return view, err
	}

	view, err = local.View(workloadID)
	if err != nil {
		return view, refusal(workloadID, err)
	}

	return view, nil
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

	connect := func(ctx context.Context) (port.Guest, error) { return enter(ctx, workloadID) }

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
