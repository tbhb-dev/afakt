// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"errors"
	"net"
	"os"
	"os/exec"
)

// DisableCoreDumps is unavailable on Windows.
func DisableCoreDumps() error { return errors.ErrUnsupported }

// SocketPair is unavailable on Windows.
func SocketPair() (net.Conn, *os.File, error) { return nil, nil, errors.ErrUnsupported }

// GuestFile is unavailable on Windows.
func GuestFile(net.Conn) (*os.File, error) { return nil, errors.ErrUnsupported }

// KillWithParent is unavailable on Windows.
func KillWithParent(*exec.Cmd) {}

// SendGuest is unavailable on Windows.
func SendGuest(net.Conn, *os.File) error { return errors.ErrUnsupported }

// Guests is unavailable on Windows.
func Guests(net.Conn) (net.Listener, error) { return nil, errors.ErrUnsupported }
