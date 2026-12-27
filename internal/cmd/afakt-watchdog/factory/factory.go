// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies the dependencies of the afakt-watchdog command.
package factory

import (
	"io"
	"net/netip"
)

// Factory holds what the command needs besides its options.
type Factory struct {
	Stdout, Stderr io.Writer
	Version        string // The program's version.
}

// Options are the settings of one check.
type Options struct {
	Service string         // The server's name in the service manager.
	Server  netip.AddrPort // The server's IP address and port.
	Folder  string         // The folder of the record.
}
