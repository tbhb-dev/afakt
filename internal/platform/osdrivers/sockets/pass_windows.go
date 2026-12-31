// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"errors"
	"net"
	"os"
)

// Pass is unavailable on Windows.
func Pass(net.Conn, *os.File) error { return errors.ErrUnsupported }

// Passed is unavailable on Windows.
func Passed(net.Conn) (net.Listener, error) { return nil, errors.ErrUnsupported }
