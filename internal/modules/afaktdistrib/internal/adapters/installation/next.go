// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"errors"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

const nextSuffix = "-next"

// Next wraps a host [programs.Driver] so afaktup-next keeps its installation root
// and command links separate from a present afaktup installation.
type Next struct {
	programs.Driver
}

// NextDriver returns a driver for afaktup-next backed by base.
func NextDriver(base programs.Driver) Next {
	return Next{Driver: base}
}

// Folders returns afaktup-next's own root folder (the host root's base name with
// "-next" appended) and a "bin" subfolder inside it for command links.
func (d Next) Folders(lookup programs.Lookup) (programs.Folders, error) {
	folders, err := d.Driver.Folders(lookup)
	if err != nil {
		return programs.Folders{}, errors.Join(err)
	}

	root := filepath.Join(filepath.Dir(folders.Root), filepath.Base(folders.Root)+nextSuffix)

	return programs.Folders{
		Root:     root,
		Commands: filepath.Join(root, "bin"),
	}, nil
}
