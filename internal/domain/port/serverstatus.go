// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

// ServerStatus is what a running server says about itself.
type ServerStatus struct {
	Version string
	// PID is the number of the server's process. Requests counts the requests to
	// its API that it's working on.
	PID, Requests int
}
