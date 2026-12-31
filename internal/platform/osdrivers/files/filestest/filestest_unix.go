// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package filestest

import "io/fs"

// HasMode reports whether the file has these permission bits.
func HasMode(info fs.FileInfo, want fs.FileMode) bool { return info.Mode().Perm() == want }
