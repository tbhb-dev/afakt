// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// MissingOutput says whether something of an output stream is gone for good at
// the end of its instance. previous and reported are what the server knew and what
// the end says. complete is up to where the stream is stored, and expected is
// the size that it should have.
func MissingOutput(previous, reported bool, complete, expected int64) bool {
	return previous || reported || complete < expected
}
