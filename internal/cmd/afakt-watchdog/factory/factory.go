// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies the dependencies of the afakt-watchdog command.
package factory

import "io"

// Factory holds what the command needs besides its options.
type Factory struct {
	Stdout, Stderr io.Writer
	Version        string // The program's version.
}
