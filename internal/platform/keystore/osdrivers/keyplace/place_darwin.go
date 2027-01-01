// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package keyplace says where a program on this system keeps a key that lasts.
package keyplace

// InFile says whether the key is a file, and not an item of the system's store of
// secrets. No system chooses the other place when its own one fails.
func InFile() bool { return false }
