// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
)

// stage is the staging folder while it holds one downloaded bundle.
type stage struct {
	inst   Installation
	folder string
}

// Stage empties the staging folder for a download.
//
//nolint:ireturn // The use case sees only the place, never its folder.
func (i Installation) Stage(context.Context) (update.Stage, error) {
	folder, err := i.emptyStaging()
	if err != nil {
		return nil, err
	}

	return stage{i, folder}, nil
}

func (s stage) Path() string { return filepath.Join(s.folder, "bundle") }

func (s stage) Add(ctx context.Context, version string) error {
	archive, err := os.Open(s.Path())
	if err == nil {
		err = errors.Join(s.inst.Add(ctx, version, archive), archive.Close())
	}

	return errors.Join(err)
}

func (s stage) Clear(context.Context) { _ = os.RemoveAll(s.folder) }
