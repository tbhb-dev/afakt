// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package idbytes reads the random part of a new resource ID.
package idbytes

import "crypto/rand"

// New returns ten fresh random bytes from the operating system. It never fails:
// crypto/rand ends the program if the system has no randomness.
func New() [10]byte {
	var random [10]byte

	rand.Read(random[:])

	return random
}
