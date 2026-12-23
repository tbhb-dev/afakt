// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"os"
	"path/filepath"
)

// Read at start, before an update can move a link that the program started through.
var ownFolder, errOwnFolder = programFolder(os.Executable()) //nolint:gochecknoglobals // Set once.

// Beside returns the path of name in the folder that really holds this program,
// however the program was started. An update installs each version in its own
// folder, so a program there starts its own version's companions.
func Beside(name string) (string, error) {
	return filepath.Join(ownFolder, name), wrap("find this program", errOwnFolder)
}
