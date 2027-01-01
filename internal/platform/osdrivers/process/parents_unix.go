// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process

import "path"

// base is the last element of a path, and nothing for no path.
func base(name string) string {
	if name == "" {
		return ""
	}

	return path.Base(name)
}
