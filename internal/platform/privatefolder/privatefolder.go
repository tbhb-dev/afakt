// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package privatefolder prepares a folder for one user only, and logs a repair.
package privatefolder

import (
	"context"
	"log/slog"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Prepare does what [folders.PrepareDirectory] does, and warns when that changed the
// permissions of a directory that was there. The warning names the directory by its use,
// because logs don't contain paths.
func Prepare(ctx context.Context, log *slog.Logger, path, use string) error {
	before, _ := os.Lstat(path)

	err := folders.PrepareDirectory(path)
	if err != nil {
		return err
	}

	after, _ := os.Lstat(path)
	if before != nil && after != nil && before.Mode() != after.Mode() {
		log.WarnContext(ctx, "changed a folder's permissions", "folder", use,
			"before", before.Mode().String(), "after", after.Mode().String())
	}

	return nil
}
