// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/files"
)

// The embedded Temporal worker launches a sibling executable. Assets are
// provisioned by the operator on the same APFS volume as the private state.
// A nil provider means that this server runs no guests.
//
//nolint:ireturn // The worker takes the provider port.
func configureWorkloads(ctx context.Context, cache string) (port.VMProvider, error) {
	assets := os.Getenv("AFAKT_STORAGE_ASSETS")
	if assets == "" {
		return nil, nil //nolint:nilnil // No provider is a valid setup.
	}

	binary, err := files.Beside("afakt-workload")
	if err != nil {
		return nil, errors.Join(err)
	}

	provider := vmprovider.Provider{
		Cache: cache, Logs: "", Sockets: "",
		Binary: binary,
		Assets: assets,
		State:  filepath.Join(assets, "run"),
		// Nobody waits at the worker's terminal for one fetch.
		Progress: nil,
	}

	// A create adopts its own live supervisor, so only report the others.
	_, stranded, err := provider.Running()
	if err != nil {
		return nil, fmt.Errorf("discover workloads: %w", err)
	}

	for _, left := range stranded {
		slog.WarnContext(ctx, "workload not adopted: its disks are kept",
			"folder", left.Dir, "reason", left.Reason)
	}

	return provider, errors.Join(ctx.Err())
}
