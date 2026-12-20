// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cmdutiltest supplies streams and runners for command tests.
package cmdutiltest

import (
	"bytes"
	"context"
	"strings"

	"go.tbhb.dev/afakt/internal/support/output"
)

// Streams returns redirected streams and their captured output.
func Streams(input string) (output.Streams, *bytes.Buffer, *bytes.Buffer) {
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)

	return output.Streams{
		Stdin:     strings.NewReader(input),
		Stdout:    stdout,
		Stderr:    stderr,
		StdinTTY:  false,
		StdoutTTY: false,
		StderrTTY: false,
	}, stdout, stderr
}

// Capture records the options passed to a command's runner.
type Capture[T any] struct {
	Calls []T
	Err   error
}

// Run saves the options and returns the configured error.
func (c *Capture[T]) Run(_ context.Context, options T) error {
	c.Calls = append(c.Calls, options)

	return c.Err
}
