// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package output owns command output formatting.
package output

import "io"

// Streams binds a command's standard streams and their terminal state.
type Streams struct {
	Stdin                          io.Reader
	Stdout, Stderr                 io.Writer
	StdinTTY, StdoutTTY, StderrTTY bool
}
