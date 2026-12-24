// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host asks the system that it runs on about files.
package host

import "io/fs"

// Owner doesn't know the user, because nothing on Windows asks for it yet.
func Owner(fs.FileInfo) (int, bool) { return 0, false }
