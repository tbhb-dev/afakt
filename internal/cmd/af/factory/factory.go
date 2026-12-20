// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies the dependencies of af commands.
package factory

import "io"

// Factory holds the streams and build label for one invocation.
type Factory struct {
	Stdout, Stderr io.Writer
	Version        string
}
