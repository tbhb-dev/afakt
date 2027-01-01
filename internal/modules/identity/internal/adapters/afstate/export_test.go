// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate

// Inside makes the state take path for what's there inside a workload only.
func (s *State) Inside(path string) { s.marker = path }

// System makes the state take a system that keeps a new key in a file, or in its
// store.
func (s *State) System(inFile bool) { s.inFile = inFile }
