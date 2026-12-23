// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afaktup commands.
package factory

import "io"

// Factory holds dependencies for one invocation.
type Factory struct {
	Stdout, Stderr io.Writer
	Version        string
}
