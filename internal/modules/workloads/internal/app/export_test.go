// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// Waiting is how many pulls the server still keeps.
func (s *SignedImages) Waiting() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.pulls)
}
