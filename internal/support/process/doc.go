// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process holds what differs by operating system about another process:
// a start that outlives the caller, its identity, a request to end, and the user
// behind a Unix socket.
//
// Ending differs by system. On macOS and Linux, Terminate sends SIGTERM, which
// the process may catch to clean up, or ignore. A nil error means that the
// signal was sent, so wait until Identity reports ErrGone, and use Kill on the
// process if that takes too long. On Windows, Terminate ends the process at once
// and it gets no chance to clean up, so ask it through a channel of your own
// first if it has state to save.
package process
