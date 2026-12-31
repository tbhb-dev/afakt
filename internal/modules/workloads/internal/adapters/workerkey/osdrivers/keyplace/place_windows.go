// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package keyplace says where a worker on this system keeps its lasting key.
package keyplace

// InFile says whether the key is a file in the worker's folder, and not an item of
// the system's store of secrets. No system chooses the other place when its own
// one fails.
func InFile() bool { return false }
