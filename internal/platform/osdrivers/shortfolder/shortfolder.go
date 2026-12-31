// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shortfolder says where a folder goes whose path is short enough for a Unix
// socket in it. Each system has Parent in a file of its own.
package shortfolder

import "path/filepath"

// The longest such folder on Windows, with its prefix: a socket's path has 107 bytes
// there, less up to 10 digits of the folder's name and `\server.sock`.
const longestWindowsFolder = 84

// nearest returns temporary, or else the nearest folder above it in which a folder with
// this prefix is short enough for Windows.
func nearest(temporary, prefix string) string {
	folder := temporary
	for len(filepath.Join(folder, prefix)) > longestWindowsFolder && filepath.Dir(folder) != folder {
		folder = filepath.Dir(folder)
	}

	return folder
}
