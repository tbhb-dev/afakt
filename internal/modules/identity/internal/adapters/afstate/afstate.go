// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afstate keeps what af has of its sign-in on a computer, as RFC 0027 has it,
// in af's state folder.
package afstate

import (
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Folder returns af's state folder: af's own folder in the state folder of afakt's
// programs.
func Folder(lookup folders.Lookup) (string, error) {
	var resolver folders.Resolver

	paths, err := resolver.Resolve(lookup, folders.Assets{File: "", Env: ""}, true)
	if err == nil && !filepath.IsAbs(paths.State) {
		err = fmt.Errorf("no absolute home folder: %w", os.ErrInvalid)
	}

	if err != nil {
		return "", fmt.Errorf("find the state folder of af: %w", err)
	}

	return filepath.Join(paths.State, "af"), nil
}
