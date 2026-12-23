// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import "path/filepath"

// macOS reports the path that started the program, which can be a link.
func programFolder(program string, err error) (string, error) {
	if err == nil {
		program, err = filepath.EvalSymlinks(program)
	}

	return filepath.Dir(program), err
}
