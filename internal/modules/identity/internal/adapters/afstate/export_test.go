// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate

// Inside makes the state take path for what's there inside a workload only.
func (s *State) Inside(path string) { s.marker = path }
