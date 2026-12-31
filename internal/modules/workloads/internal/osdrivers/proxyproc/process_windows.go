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

// PassesServerSockets reports false until Windows can pass connected server sockets
// to the workload proxy.
func PassesServerSockets() bool { return false }

// SocketFile is unavailable on Windows.
func SocketFile(net.Conn) (*os.File, error) { return nil, errors.ErrUnsupported }

// KillWithParent is unavailable on Windows.
func KillWithParent(*exec.Cmd) {}
