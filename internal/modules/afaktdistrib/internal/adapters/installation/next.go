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
// "-next" appended) and the folder for its commands. Where the driver puts the
// commands inside its root, they're at the same place in this one. Elsewhere,
// they're in a "bin" subfolder.
func (d Next) Folders(lookup programs.Lookup) (programs.Folders, error) {
	folders, err := d.Driver.Folders(lookup)
	if err != nil {
		return programs.Folders{}, errors.Join(err)
	}

	root := filepath.Join(filepath.Dir(folders.Root), filepath.Base(folders.Root)+nextSuffix)

	inside, err := filepath.Rel(folders.Root, folders.Commands)
	if err != nil || !filepath.IsLocal(inside) {
		inside = "bin"
	}

	return programs.Folders{Root: root, Commands: filepath.Join(root, inside)}, nil
}
