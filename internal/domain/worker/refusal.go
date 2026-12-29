// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

// RefusalError is the server's final answer that it takes no message about a start
// from this worker.
type RefusalError struct {
	// Answer is the server's code for it, such as not-found.
	Answer string
}

func (r RefusalError) Error() string { return "the server refused it for good: " + r.Answer }
