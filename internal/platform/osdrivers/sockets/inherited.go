// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"fmt"
	"net"
	"os"
)

// Inherited returns the connection that the program which started this one left at a descriptor, and closes the
// descriptor. It works for a socket of Unix or of the internet, and always fails on Windows.
func Inherited(descriptor uintptr, name string) (net.Conn, error) {
	file := os.NewFile(descriptor, name)
	if file == nil {
		return nil, fmt.Errorf("descriptor %d: %w", descriptor, os.ErrInvalid)
	}

	defer func() { _ = file.Close() }() // The connection has a copy.

	conn, err := net.FileConn(file)
	if err != nil {
		return nil, fmt.Errorf("descriptor %d: %w", descriptor, err)
	}

	return conn, nil
}
