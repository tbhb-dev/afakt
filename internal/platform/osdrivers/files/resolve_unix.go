// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import "path/filepath"

func resolve(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)

	return resolved, wrap("resolve path", err)
}
