// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate

// System makes the state take a system that keeps a new key in a file, or in its
// store.
func (s *State) System(inFile bool) { s.inFile = inFile }
