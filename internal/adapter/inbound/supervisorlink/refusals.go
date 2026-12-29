// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import "sync"

// refusalLimit bounds how many workers the memory of refusals holds, because anything
// on the socket can make up IDs.
const refusalLimit = 1024

// refusals remembers the last refusal of each worker. A worker that stays refused
// reports every ten seconds, and the log gets one line for it.
type refusals struct {
	mu   sync.Mutex
	last map[string]string // The code by the worker's ID, which can be empty.
}

func newRefusals() *refusals {
	return &refusals{mu: sync.Mutex{}, last: map[string]string{}}
}

// news remembers a refusal, and says whether the log has no line for it yet.
func (r *refusals) news(identifier, code string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	known, found := r.last[identifier]
	if found && known == code {
		return false
	}

	// Starting over costs a repeated line at most.
	if !found && len(r.last) >= refusalLimit {
		clear(r.last)
	}

	r.last[identifier] = code

	return true
}

// accepted forgets the refusal of a worker whose report worked, and the one from before
// anybody read whose report it was. Reports get through again, so the next is news.
func (r *refusals) accepted(identifier string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.last, identifier)
	delete(r.last, "")
}
