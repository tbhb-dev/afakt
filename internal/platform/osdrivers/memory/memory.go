// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package memory says how much memory the computer has.
package memory

// Total returns the computer's memory in bytes, without swap.
func Total() (uint64, error) {
	return total()
}
