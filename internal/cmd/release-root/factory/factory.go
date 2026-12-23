// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies the dependencies of release-root commands.
package factory

import "io"

// Factory holds the streams and environment lookup of one invocation.
type Factory struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Terminal       bool // Standard output is a terminal.
}
