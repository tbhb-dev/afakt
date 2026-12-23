// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"os"
	"path/filepath"
)

// Windows reports the path that started the program, which can go through a
// directory junction. [filepath.EvalSymlinks] doesn't follow one.
func programFolder(program string, err error) (string, error) {
	folder := filepath.Dir(program)

	target, notLink := os.Readlink(folder)
	if notLink == nil {
		folder = target
	}

	return folder, err
}
