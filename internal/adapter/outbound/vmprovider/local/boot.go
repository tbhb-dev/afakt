// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/program"
)

// boot starts one workload with the folders that [Host.Open] found.
type boot struct {
	provider vmprovider.Provider
	free     func(folder string) (uint64, error)
}

// Prepare finds the supervisor beside this program. Then it makes the folders, closes
// them to other users, and makes the disks that aren't there yet.
func (b *boot) Prepare(context.Context) (app.Disk, error) {
	binary, err := program.Find("afakt-workload")
	if err != nil {
		return app.Disk{Free: 0, Template: ""}, errors.Join(err)
	}

	b.provider.Binary = binary

	return b.storage()
}

// Resolve returns Alpine without an image.
func (b *boot) Resolve(_ context.Context, image string) (string, error) {
	if image != "" {
		ref, err := vmprovider.NormalizeImage(image)

		return ref, errors.Join(err)
	}

	// A prepared offline fixture contains the digest of its Alpine image.
	data, err := os.ReadFile(filepath.Join(b.provider.Assets, "digest"))
	if err == nil {
		return "alpine@" + strings.TrimSpace(string(data)), nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return "alpine", nil
	}

	return "", errors.Join(err)
}

// Launch boots a workload that outlives this command.
//
//nolint:ireturn // The provider returns the Guest port.
func (b *boot) Launch(ctx context.Context, start app.Start) (port.Guest, error) {
	provider := b.provider
	provider.Profile = start.Profile

	guest, err := provider.Launch(ctx, start.Spec)

	return guest, errors.Join(err)
}

// Run boots a workload for a command that waits for its main process.
//
//nolint:ireturn // Its caller wants the interface.
func (b *boot) Run(ctx context.Context, start app.Start) (app.Attached, error) {
	provider := b.provider
	provider.Profile = start.Profile

	attached, err := provider.Run(ctx, start.Spec,
		vmprovider.Client{Remove: start.Remove, Worker: start.Worker})
	if err != nil || attached == nil {
		return nil, errors.Join(err) // A nil *Attached would be an app.Attached that isn't nil.
	}

	return attached, nil
}

// storage does what Prepare does after it has the supervisor.
func (b *boot) storage() (app.Disk, error) {
	var disk app.Disk

	provider := b.provider

	err := provider.CheckControlPath()
	if err != nil {
		return disk, errors.Join(err)
	}

	for _, folder := range []string{provider.Assets, provider.State, provider.Cache, provider.Logs} {
		// An assets folder of the operator's own has no log folder beside it.
		if folder == "" {
			continue
		}

		// A folder that was already there may be open to others.
		err = host.New().MakePrivate(folder)
		if err != nil {
			return disk, errors.Join(err)
		}
	}

	err = vmprovider.PrepareDisks(provider.Assets)
	if err != nil {
		return disk, errors.Join(err)
	}

	disk.Template = filepath.Join(provider.Assets, "workspace.ext4")

	disk.Free, err = b.free(provider.State)
	if err != nil {
		return disk, fmt.Errorf("read the free space of the disk for workloads: %w", err)
	}

	return disk, nil
}
