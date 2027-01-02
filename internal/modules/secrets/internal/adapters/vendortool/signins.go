// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

const signInFolder = "sign-ins" // Beside the database.

var errNoFolder = errors.New("the server has no folder")

// PrepareSignIns returns the folders for vendors' tools beside a server's database in
// store, after it has deleted what a crash left there. The homes are in the path of store
// without its symbolic links, so a link that someone moves later leads nowhere new. The
// caller holds the lock of store, so whatever is left there belongs to a dead server.
func PrepareSignIns(ctx context.Context, log *slog.Logger, store string) (Homes, error) {
	var none Homes

	if store == "" {
		return none, errNoFolder
	}

	resolved, err := programs.Real(store)
	homes := Homes{Root: filepath.Join(resolved, signInFolder)}

	if err == nil {
		err = refuseNonFolder(homes.Root)
	}

	if err == nil {
		err = folders.PrepareDirectory(homes.Root)
	}

	if err != nil {
		log.WarnContext(ctx, "the server can't create secrets", "error", err)
		warnLeft(ctx, log, store)

		return none, err
	}

	err = homes.Sweep(ctx)
	if err != nil {
		log.WarnContext(ctx, "cleanup of old sign-ins incomplete", "error", err)
	}

	return homes, nil
}

// refuseNonFolder refuses anything at path but a folder, such as a link. The sweep
// deletes what's in sign-ins, so it must not follow a link to someone's other files.
func refuseNonFolder(path string) error {
	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("inspect the folder for sign-ins: %w", err)
	case info.Mode().Type() != fs.ModeDir:
		return fmt.Errorf("%q isn't a folder: %w", path, os.ErrInvalid)
	}

	return nil
}

// warnLeft names the folder for vendors' tools if a crash left something there that this
// server doesn't delete, because it can't use the folder.
func warnLeft(ctx context.Context, log *slog.Logger, store string) {
	folder := filepath.Join(store, signInFolder)

	left, _ := os.ReadDir(folder) // Usually, there's no such folder.
	if len(left) > 0 {
		log.WarnContext(ctx, "an old sign-in is left and can hold a token", "folder", folder)
	}
}
